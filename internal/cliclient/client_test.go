package cliclient_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"

	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
)

// The counters the monitor prints come from the daemon's own stats endpoint,
// which has always carried them. The CLI reported zeros because it read a
// transport that carried no protocol breakdown at all.
func TestStatsCarriesThePerProtocolCounters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/stats" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"interface":"eth0","deviceCount":75,"stack":{
			"packetsSent":6902,"packetsReceived":25758,
			"arpRequests":5,"arpReplies":3,"icmpRequests":2,"icmpReplies":1,
			"dnsQueries":7,"dhcpRequests":4,"snmpQueries":11,"errors":0}}`))
	}))
	defer server.Close()

	stats := fetch(t, server.URL)
	if stats.Stack.SNMPQueries != 11 || stats.Stack.DNSQueries != 7 {
		t.Errorf("stack = %+v, want the served counters", stats.Stack)
	}
	// One column each for ARP and ICMP, so request and reply are summed.
	if stats.Stack.ARP() != 8 {
		t.Errorf("ARP() = %d, want 8", stats.Stack.ARP())
	}
	if stats.Stack.ICMP() != 3 {
		t.Errorf("ICMP() = %d, want 3", stats.Stack.ICMP())
	}
}

// The old failure told an operator "no NIAC simulation running" while several
// were running. Say what was actually tried instead.
func TestUnreachableDaemonNamesTheAddress(t *testing.T) {
	client, err := cliclient.New(cliclient.Config{BaseURL: "http://127.0.0.1:1", Insecure: true})
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.Stats(context.Background())
	if !errors.Is(err, cliclient.ErrDaemonUnreachable) {
		t.Fatalf("error = %v, want ErrDaemonUnreachable", err)
	}
	if !strings.Contains(err.Error(), "127.0.0.1:1") {
		t.Errorf("error = %v, want it to name the address tried", err)
	}
}

// A daemon on a non-loopback address wants a token, and the operator needs to
// be told which one.
func TestTokenRefusalSaysWhatToSet(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	client, err := cliclient.New(cliclient.Config{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Stats(context.Background())
	if !errors.Is(err, cliclient.ErrUnauthorized) {
		t.Fatalf("error = %v, want ErrUnauthorized", err)
	}
	if !strings.Contains(err.Error(), "NIAC_API_TOKEN") {
		t.Errorf("error = %v, want it to name the variable to set", err)
	}
}

// A token, when set, has to actually reach the daemon.
func TestTokenIsSent(t *testing.T) {
	var seen string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"interface":"eth0"}`))
	}))
	defer server.Close()

	client, err := cliclient.New(cliclient.Config{BaseURL: server.URL, Token: "s3cret"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.Stats(context.Background()); err != nil {
		t.Fatal(err)
	}
	if seen != "Bearer s3cret" {
		t.Errorf("Authorization = %q", seen)
	}
}

func fetch(t *testing.T, baseURL string) *cliclient.Stats {
	t.Helper()
	client, err := cliclient.New(cliclient.Config{BaseURL: baseURL})
	if err != nil {
		t.Fatal(err)
	}
	stats, err := client.Stats(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	return stats
}

func TestNewRefusesCertPEMWithoutACertificate(t *testing.T) {
	_, err := cliclient.New(cliclient.Config{
		BaseURL:    "https://127.0.0.1:1",
		CertPEM:    []byte("not a certificate"),
		CertSource: "/var/lib/niac/certs/server.crt",
	})
	if !errors.Is(err, cliclient.ErrRequestFailed) || !strings.Contains(err.Error(), "/var/lib/niac/certs/server.crt") {
		t.Fatalf("err = %v, want a refusal naming the certificate's source", err)
	}
}

// pinnedServer records the bearer of every request that reaches it.
func pinnedServer(t *testing.T) (*httptest.Server, string, *[]string) {
	t.Helper()
	var bearers []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bearers = append(bearers, r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"interface":"eth0"}`))
	}))
	t.Cleanup(server.Close)
	// The test server's certificate names 127.0.0.1, not localhost: the pin,
	// not the name, is what admits it.
	return server, strings.Replace(server.URL, "127.0.0.1", "localhost", 1), &bearers
}

func statsWithPin(baseURL, pin string) error {
	client, err := cliclient.New(cliclient.Config{BaseURL: baseURL, Token: "local-credential", Pin: pin})
	if err != nil {
		return err
	}
	_, err = client.Stats(context.Background())
	return err
}

// A pinned daemon is trusted by the certificate it published, not by its
// name: an operator's certificate names the host as the network knows it, and
// the CLI dials loopback.
func TestPinTrustsThePublishedCertificate(t *testing.T) {
	server, viaLocalhost, bearers := pinnedServer(t)
	if err := statsWithPin(viaLocalhost, httpserver.Fingerprint(server.Certificate().Raw)); err != nil {
		t.Fatal(err)
	}
	if len(*bearers) != 1 || (*bearers)[0] != "Bearer local-credential" {
		t.Errorf("bearers sent = %q, want the credential once", *bearers)
	}
}

// Any other certificate fails the handshake, before a request is written, so
// the credential never leaves the host.
func TestPinRefusesAnotherCertificateWithoutSendingTheBearer(t *testing.T) {
	_, viaLocalhost, bearers := pinnedServer(t)
	err := statsWithPin(viaLocalhost, httpserver.Fingerprint([]byte("another certificate")))
	if len(*bearers) != 0 {
		t.Errorf("bearers sent to a mismatched daemon = %q, want none", *bearers)
	}
	if !errors.Is(err, cliclient.ErrRequestFailed) ||
		!strings.Contains(err.Error(), "does not match the fingerprint") ||
		!strings.Contains(err.Error(), "Restart the daemon") {
		t.Errorf("err = %v, want the mismatch named with what to do", err)
	}
}
