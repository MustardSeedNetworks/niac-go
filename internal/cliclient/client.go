// Package cliclient talks to a running NIAC daemon over its HTTPS API.
//
// The CLI used to reach the daemon through a unix socket. That server was
// removed in #1012 as a dead subsystem — the daemon serves over internal/api —
// but the commands built on it were left behind, so `niac monitor`, `logs`,
// `neighbors`, `dump` and `topology` failed every time with "no NIAC simulation
// running" even while simulations were running. They speak to the API now,
// which is the surface the daemon actually serves.
package cliclient

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
)

// DefaultBaseURL is where the daemon listens unless it was told otherwise.
const DefaultBaseURL = "https://127.0.0.1:8445"

const requestTimeout = 30 * time.Second

var (
	// ErrDaemonUnreachable reports that no daemon answered. It carries the
	// address tried, because the usual cause is a daemon on another port.
	ErrDaemonUnreachable = errors.New("no NIAC daemon is answering")
	// ErrUnauthorized reports that the daemon refused the credential this client
	// presented, or that it presented none.
	ErrUnauthorized = errors.New("the daemon refused the request's credentials")
	// ErrForbidden reports that the supplied token cannot mutate daemon state.
	ErrForbidden = errors.New("the daemon token lacks read-write scope")
	// ErrRequestFailed reports a non-2xx answer that is not an auth failure.
	ErrRequestFailed = errors.New("daemon request failed")
)

// Config describes how to reach the daemon.
type Config struct {
	// BaseURL defaults to DefaultBaseURL, overridden by NIAC_API_URL.
	BaseURL string
	// Token authenticates the request: an API token, or the local credential
	// a daemon on this host publishes (cmd/niac reads it). NIAC_API_TOKEN is
	// read when this is empty.
	Token string
	// CertPEM is the daemon's self-signed certificate, trusted as a root so
	// the connection is verified rather than waved through. The caller reads
	// it once, so the bytes it vetted are the bytes trusted. Empty means the
	// system trust store.
	CertPEM []byte
	// CertSource names where CertPEM came from, for error messages.
	CertSource string
	// TrustNote explains why CertPEM is empty - what the search for the
	// daemon's certificate found - and is quoted when verification then fails.
	TrustNote string
	// Pin is the SHA-256 fingerprint, in httpserver.Fingerprint's form, of the
	// leaf certificate a daemon on this host serves. The daemon publishes it
	// beside its local credential, so the connection is verified whether it
	// serves its self-signed pair or an operator's certificate, and the
	// hostname is not checked: an operator's certificate names the host as the
	// network knows it, not the loopback address the CLI dials.
	Pin string
	// Insecure skips verification. It exists for a daemon whose certificate
	// this host cannot see, and says so on the command line.
	Insecure bool
	// Reload re-reads the local credential a daemon on this host publishes.
	// The daemon replaces it on a schedule and a restart ends it, so a
	// command that is refused re-reads it once and retries. Nil for a token
	// from NIAC_API_TOKEN or the command line, which has nothing to re-read.
	Reload func() string
}

// Client provides typed access to a running daemon.
type Client struct {
	baseURL    string
	token      string
	reload     func() string
	certSource string
	trustNote  string
	http       *http.Client
}

// New builds a client, resolving the address, token and trust settings.
func New(cfg Config) (*Client, error) {
	base := cfg.BaseURL
	if base == "" {
		base = os.Getenv("NIAC_API_URL")
	}
	if base == "" {
		base = DefaultBaseURL
	}
	if _, err := url.Parse(base); err != nil {
		return nil, fmt.Errorf("invalid daemon address %q: %w", base, err)
	}
	token := cfg.Token
	if token == "" {
		token = os.Getenv("NIAC_API_TOKEN")
	}
	transport, err := newTransport(cfg)
	if err != nil {
		return nil, err
	}

	return &Client{
		baseURL:    strings.TrimSuffix(base, "/"),
		token:      token,
		reload:     cfg.Reload,
		certSource: cfg.CertSource,
		trustNote:  cfg.TrustNote,
		http:       &http.Client{Transport: transport},
	}, nil
}

// BaseURL is the address this client talks to, for error messages that need to
// tell an operator where it looked.
func (c *Client) BaseURL() string { return c.baseURL }

func newTransport(cfg Config) (*http.Transport, error) {
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	switch {
	case cfg.Insecure:
		// Explicitly asked for on the command line: the daemon's certificate is
		// not visible from this host.
		tlsConfig.InsecureSkipVerify = true
	case cfg.Pin != "":
		// The chain and name checks are replaced, not skipped:
		// VerifyConnection accepts exactly the one published certificate.
		tlsConfig.InsecureSkipVerify = true
		tlsConfig.VerifyConnection = pinnedLeaf(cfg.Pin)
	case len(cfg.CertPEM) > 0:
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(cfg.CertPEM) {
			return nil, fmt.Errorf("%w: %s holds no certificate", ErrRequestFailed, cfg.CertSource)
		}
		tlsConfig.RootCAs = pool
	}

	return &http.Transport{TLSClientConfig: tlsConfig}, nil
}

// errPinMismatch reports a daemon serving a certificate other than the one
// published on this host.
var errPinMismatch = errors.New("the daemon's certificate does not match the fingerprint it published on this host")

// pinnedLeaf accepts a connection only when the leaf certificate's
// fingerprint is pin.
func pinnedLeaf(pin string) func(tls.ConnectionState) error {
	return func(state tls.ConnectionState) error {
		if len(state.PeerCertificates) == 0 {
			return errPinMismatch
		}
		got := httpserver.Fingerprint(state.PeerCertificates[0].Raw)
		if subtle.ConstantTimeCompare([]byte(got), []byte(pin)) != 1 {
			return fmt.Errorf("%w (served %s)", errPinMismatch, got)
		}
		return nil
	}
}

// get fetches one JSON document from the daemon into out.
func (c *Client) get(ctx context.Context, path string, out any) error {
	// A stream stays open for as long as the caller wants; a plain fetch does
	// not, and should give up rather than hang a script.
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	body, err := c.open(ctx, path)
	if err != nil {
		return err
	}
	defer body.Close()

	if err = json.NewDecoder(body).Decode(out); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}

	return nil
}

// open starts a request and hands back the body, which the caller closes. A
// stream endpoint stays open until the context ends. A refused credential is
// re-read once (reloadToken) and the request retried.
func (c *Client) open(ctx context.Context, path string) (io.ReadCloser, error) {
	body, err := c.openOnce(ctx, path)
	if errors.Is(err, ErrUnauthorized) && c.reloadToken() {
		return c.openOnce(ctx, path)
	}
	return body, err
}

// reloadToken picks up a credential the daemon published since this client
// read its own, and reports whether there is a different one to retry with.
func (c *Client) reloadToken() bool {
	if c.reload == nil {
		return false
	}
	token := c.reload()
	if token == "" || token == c.token {
		return false
	}
	c.token = token
	return true
}

func (c *Client) openOnce(ctx context.Context, path string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("build request for %s: %w", path, err)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, c.transportError(path, err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		defer resp.Body.Close()
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxErrorResponseSize))
		if readErr != nil {
			return nil, fmt.Errorf("read %s response: %w", path, readErr)
		}

		return nil, responseError(resp, path, body, parseAPIError(resp.StatusCode, body))
	}

	return resp.Body, nil
}

func (c *Client) transportError(path string, err error) error {
	if errors.Is(err, errPinMismatch) {
		return fmt.Errorf("%w at %s: %w; the credential was not sent. Restart the daemon so it republishes "+
			"its credential, or run `niac setup` again", ErrRequestFailed, c.baseURL, err)
	}
	if _, ok := errors.AsType[*net.OpError](err); ok {
		return fmt.Errorf("%w at %s: is the daemon running?", ErrDaemonUnreachable, c.baseURL)
	}
	if certErr, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return c.trustError(certErr)
	}

	return fmt.Errorf("request %s: %w", path, err)
}

// trustError says what failed verification, why, and what to do next: the
// client never falls back to skipping the check on its own.
func (c *Client) trustError(err *tls.CertificateVerificationError) error {
	const next = "run `sudo niac install-ca` to trust the daemon's certificate system-wide, " +
		"or pass --cacert <path to the daemon's certs/server.crt>"
	if c.certSource != "" {
		return fmt.Errorf("%w: trusted %s, which the daemon at %s does not match "+
			"(was its certificate regenerated?); %s: %w",
			ErrRequestFailed, c.certSource, c.baseURL, next, err)
	}
	why := c.trustNote
	if why == "" {
		why = "no daemon certificate was supplied, so the system trust store was used"
	}

	return fmt.Errorf("%w: cannot verify the daemon at %s: %s; %s: %w",
		ErrRequestFailed, c.baseURL, why, next, err)
}
