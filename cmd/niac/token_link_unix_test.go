// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/release"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// The token file that takes the place of a link is the service's, or NIAC would not
// start, and what the link led to stays root's.
func TestRootCommandsGiveTheServiceTheTokenFile(t *testing.T) {
	needRoot(t)
	const name = "conf/tokens.json"
	for _, link := range []string{"conf", name} {
		t.Run(link, func(t *testing.T) {
			p := newPackagedInstall(t)
			must(t, os.MkdirAll(filepath.Join(p.outside, "conf"), 0o700))
			must(t, os.WriteFile(filepath.Join(p.outside, name), []byte(rootOnly), 0o600))
			must(
				t,
				os.WriteFile(
					filepath.Join(p.state, "api-token-file.json"),
					[]byte(`{"format":1,"path":"`+name+`"}`),
					0o600,
				),
			)
			if link == name {
				must(t, os.Mkdir(filepath.Join(p.state, "conf"), 0o700))
			}
			must(t, os.Symlink(filepath.Join(p.outside, link), filepath.Join(p.state, link)))

			err := updatepolicy.KeepTokenFile(t.Context(), p.state, p.state, false)
			if !errors.Is(err, updatepolicy.ErrTokensDropped) {
				t.Fatalf("KeepTokenFile = %v, want ErrTokensDropped", err)
			}
			for path, want := range map[string]uint32{
				filepath.Join(p.state, link): testServiceUID, filepath.Join(p.state, name): testServiceUID,
				filepath.Join(p.outside, name): 0,
			} {
				info, statErr := os.Lstat(path)
				must(t, statErr)
				if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Uid != want {
					t.Errorf("%s belongs to %+v, want account %d", path, info.Sys(), want)
				}
			}
			if got, readErr := os.ReadFile(filepath.Join(p.outside, name)); readErr != nil || string(got) != rootOnly {
				t.Errorf("the file outside is %q (%v)", got, readErr)
			}
		})
	}
}

// swapNothing is a release whose packages change nothing: only the data goes back.
type swapNothing struct{}

func (swapNothing) Latest(context.Context) (string, error) { return "v0.2.0", nil }
func (swapNothing) Open(context.Context, string, string) (io.ReadCloser, error) {
	return nil, errors.New("not used")
}
func (swapNothing) Verify(string, string, string) error { return nil }
func (swapNothing) Fetch(_ context.Context, _ release.Source, tag, asset, dir string) (string, error) {
	path := filepath.Join(dir, asset)
	return path, os.WriteFile(path, []byte(tag), 0o600)
}
func (swapNothing) Name() string                            { return "none" }
func (swapNothing) Asset(version, _ string) (string, error) { return "niac_" + version, nil }
func (swapNothing) Apply(context.Context, string) error     { return nil }
func (swapNothing) Reapply(context.Context, string) error   { return nil }
func (swapNothing) Stop(context.Context) error              { return nil }
func (swapNothing) Start(context.Context) error             { return nil }
func (swapNothing) Restarts(context.Context) (int, error)   { return 0, nil }
func (swapNothing) Down(context.Context) (bool, error)      { return false, nil }

// runAsService runs the daemon as the service's account until it is up, asks it for
// its version with token, and stops it. It returns the status of that answer.
func (p packagedInstall) runAsService(token string) int {
	p.t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	must(p.t, err)
	address := listener.Addr().String()
	must(p.t, listener.Close())

	// The account need not reach where the test was built.
	self, err := os.ReadFile(os.Args[0])
	must(p.t, err)
	niac := filepath.Join(filepath.Dir(p.state), "niac")
	must(p.t, os.WriteFile(niac, self, 0o755))
	certs := filepath.Join(p.state, "certs")
	var out bytes.Buffer
	cmd := exec.CommandContext(p.t.Context(), niac, "daemon",
		"--listen", address, "--token-file", p.tokenFile(), "--cert-dir", certs)
	cmd.Dir, cmd.Stdout, cmd.Stderr = p.state, &out, &out
	cmd.Env = append(os.Environ(), commandEnv+"=1", "HOME="+p.state, "NIAC_LIBRARY_ROOT="+p.library)
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: testServiceUID, Gid: testServiceUID}}
	must(p.t, cmd.Start())
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()

	for deadline := time.Now().Add(commandLimit); ; time.Sleep(100 * time.Millisecond) {
		status, askErr := askVersion(p.t.Context(), address, filepath.Join(certs, "server.crt"), token)
		if askErr == nil {
			must(p.t, cmd.Process.Signal(syscall.SIGTERM))
			<-ended
			return status
		}
		select {
		case err = <-ended:
			p.t.Fatalf("the daemon ended: %v\n%s", err, out.String())
		default:
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			<-ended
			p.t.Fatalf("the daemon does not answer\n%s", out.String())
		}
	}
}

// askVersion asks the daemon at address, whose certificate is in certFile.
func askVersion(ctx context.Context, address, certFile, token string) (int, error) {
	certificate, err := os.ReadFile(certFile)
	if err != nil {
		return 0, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(certificate) {
		return 0, errors.New("the certificate is not whole yet")
	}
	client := &http.Client{Timeout: time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, ServerName: "localhost"},
	}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+address+"/api/v1/version", nil)
	if err != nil {
		return 0, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	answer, err := client.Do(request)
	if err != nil {
		return 0, err
	}

	return answer.StatusCode, answer.Body.Close()
}

// A whole rollback as root, on what the service's own daemon left: the older release
// then starts as the service and accepts no token.
func TestRootCommandsGoBackWithALinkedTokenFile(t *testing.T) {
	p := newPackagedInstall(t)
	p.setUp()
	created, err := p.asRoot("token", "create", "--name", "linked", "--scope", "admin", "--token-file", p.tokenFile())
	must(t, err)
	target := filepath.Join(filepath.Dir(p.state), "tokens-elsewhere", "tokens.json")
	must(t, os.Mkdir(filepath.Dir(target), 0o700))
	must(t, os.Rename(p.tokenFile(), target))
	must(t, os.Symlink(target, p.tokenFile()))
	p.giveToService(filepath.Dir(target), p.tokenFile())
	before, err := os.ReadFile(target)
	must(t, err)
	token := tokenIn(t, created)
	if status := p.runAsService(token); status != http.StatusOK {
		t.Fatalf("before the update the token is answered with %d", status)
	}

	product := updatepolicy.Product()
	// An update on macOS writes out the installed files. A NIAC on this Mac is not the test's.
	product.DarwinBinary, product.LaunchdLabel = filepath.Join(t.TempDir(), "niac"), "niac.test"
	updater := &update.Updater{
		Product: product, Verifier: swapNothing{}, Source: swapNothing{}, Method: swapNothing{},
		DataDir: p.dataDir, LockDir: p.dataDir, Running: "0.1.0", GOARCH: "amd64",
		Health: func(context.Context, string) error { return nil },
	}
	finish := updatepolicy.Extend(t.Context(), updater)
	if _, err = updater.Run(t.Context()); err != nil {
		t.Fatalf("the update: %v", err)
	}
	updater.Running = "0.2.0"
	must(t, update.SaveRequest(p.dataDir, update.Request{
		Action: update.ActionRollback, Version: "0.1.0",
		Trigger: update.TriggerRequest, RequestedAt: time.Now(), By: "admin",
	}))
	if got, runErr := updater.Run(t.Context()); runErr != nil || got != "0.1.0" {
		t.Fatalf("the rollback = %q, %v", got, runErr)
	}
	if err = finish(); !errors.Is(err, updatepolicy.ErrTokensDropped) {
		t.Errorf("the outcome says %v", err)
	}

	for _, path := range []string{p.dataDir, p.tokenFile()} {
		if owner := ownerUID(t, path); owner != testServiceUID {
			t.Errorf("%s belongs to %d after the rollback", path, owner)
		}
	}
	if status := p.runAsService(token); status != http.StatusUnauthorized {
		t.Errorf("after the rollback the token is answered with %d", status)
	}
	if after, readErr := os.ReadFile(target); readErr != nil || !bytes.Equal(before, after) {
		t.Errorf("the file outside was changed (%v)", readErr)
	}
}

func tokenIn(t *testing.T, output string) string {
	t.Helper()
	fields := strings.Fields(output)
	if len(fields) == 0 {
		t.Fatal("no token was printed")
	}
	return fields[len(fields)-1]
}
