package caseclient_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"

	"github.com/MustardSeedNetworks/roots/pkg/passkey/passkeytest"

	"github.com/MustardSeedNetworks/niac-go/internal/storage"
)

const base = "https://localhost:8445"

type client struct {
	t *testing.T
	c *http.Client
}

func newClient(t *testing.T) *client {
	jar, _ := cookiejar.New(nil)
	transport := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	return &client{t, &http.Client{Jar: jar, Timeout: 15 * time.Second, Transport: transport}}
}

func (c *client) do(method, path string, body []byte, h map[string]string) (int, []byte) {
	req, _ := http.NewRequest(method, base+path, bytes.NewReader(body))
	req.Header.Set("Origin", base)
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range h {
		req.Header.Set(k, v)
	}
	r, err := c.c.Do(req)
	if err != nil {
		return 0, []byte(err.Error())
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, b
}

func (c *client) must(want int, method, path string, body []byte, h map[string]string) []byte {
	c.t.Helper()
	code, b := c.do(method, path, body, h)
	if code != want {
		c.t.Fatalf("%s %s: %d %s", method, path, code, b)
	}
	return b
}

func field(b []byte, name string) string {
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	s, _ := m[name].(string)
	return s
}

func (c *client) csrf() map[string]string {
	b := c.must(200, "GET", "/api/v1/csrf-token", nil, nil)
	v := field(b, "token")
	if v == "" {
		v = field(b, "csrfToken")
	}
	return map[string]string{"X-CSRF-Token": v}
}

func creds(user, pw string) []byte {
	return []byte(fmt.Sprintf(`{"username":%q,"password":%q}`, user, pw))
}

func (c *client) grant(pw string) map[string]string {
	h := c.csrf()
	h["X-Niac-Step-Up"] = field(
		c.must(200, "POST", "/api/v1/auth/step-up", []byte(fmt.Sprintf(`{"password":%q}`, pw)), c.csrf()),
		"token",
	)
	return h
}

func code(secret string) string {
	k, _ := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.TrimRight(secret, "="))
	m := hmac.New(sha1.New, k)
	_ = binary.Write(m, binary.BigEndian, uint64(time.Now().Unix()/30))
	d := m.Sum(nil)
	o := d[len(d)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(d[o:])&0x7fffffff)%1000000)
}

func passkeySignIn(t *testing.T, a *passkeytest.Authenticator) (int, []byte) {
	c := newClient(t)
	st, b := c.do("POST", "/api/v1/auth/passkey/login/begin", nil, nil)
	if st != 200 {
		return st, b
	}
	var o protocol.PublicKeyCredentialRequestOptions
	if err := json.Unmarshal(b, &o); err != nil {
		t.Fatal(err)
	}
	return c.do("POST", "/api/v1/auth/passkey/login/finish", a.Assert(t, o.Challenge.String(), a.Handle), nil)
}

func read(name string) string {
	b, _ := os.ReadFile(os.Getenv("CASEDIR") + "/" + name)
	return strings.TrimSpace(string(b))
}

// Fills the other account, waits for /root/check, then says what still works.
func TestCase(t *testing.T) {
	other, theirs, mine := read("other.pw"), read("theirs.tok"), read("mine.pw")
	c := newClient(t)
	c.must(200, "POST", "/api/v1/auth/login", creds("other", other), nil)
	b := c.must(200, "POST", "/api/v1/auth/passkeys/begin", nil, c.grant(other))
	var o protocol.PublicKeyCredentialCreationOptions
	if err := json.Unmarshal(b, &o); err != nil {
		t.Fatal(err)
	}
	var handle protocol.URLEncodedBase64
	if err := handle.UnmarshalJSON([]byte(`"` + o.User.ID.(string) + `"`)); err != nil {
		t.Fatal(err)
	}
	a := passkeytest.New(t, "localhost", base)
	body, _ := json.Marshal(
		map[string]any{"name": "laptop", "credential": json.RawMessage(a.Register(t, o.Challenge.String(), handle))},
	)
	c.must(200, "POST", "/api/v1/auth/passkeys/finish", body, c.csrf())
	secret := field(c.must(200, "POST", "/api/v1/auth/totp/begin", nil, c.grant(other)), "secret")
	c.must(204, "POST", "/api/v1/auth/totp/confirm", []byte(`{"code":"`+code(secret)+`"}`), c.csrf())
	bearer := map[string]string{"Authorization": "Bearer " + theirs}
	report := func() {
		st, said := newClient(t).do("POST", "/api/v1/auth/login", creds("other", other), nil)
		fmt.Fprintf(
			os.Stdout,
			"  other: password %d (TOTP asked: %v)",
			st,
			strings.Contains(string(said), `"totpRequired":true`),
		)
		st, _ = passkeySignIn(t, a)
		fmt.Fprintf(os.Stdout, ", passkey %d", st)
		st, _ = newClient(t).do("GET", "/api/v1/devices", nil, bearer)
		fmt.Fprintf(os.Stdout, ", token %d\n", st)
	}
	report()
	_ = os.WriteFile(os.Getenv("CASEDIR")+"/filled", nil, 0o600)
	for range 1800 {
		if _, err := os.Stat(os.Getenv("CASEDIR") + "/check"); err == nil {
			break
		}
		time.Sleep(time.Second)
	}
	report()
	m := newClient(t)
	st, b := m.do("POST", "/api/v1/auth/login", creds("operator", mine), nil)
	fmt.Fprintf(
		os.Stdout,
		"  operator: password %d (TOTP asked: %v)\n",
		st,
		strings.Contains(string(b), `"totpRequired":true`),
	)
	_, b = m.do("GET", "/api/v1/setup/status", nil, nil)
	fmt.Fprintf(os.Stdout, "  setup status %s\n", strings.TrimSpace(string(b)))
	_, b = m.do("GET", "/api/v1/history", nil, nil)
	fmt.Fprintf(os.Stdout, "  run history has the old run: %v\n", strings.Contains(string(b), "the-old-run"))
	for _, p := range []string{"/api/v1/library/networks", "/api/v1/library"} {
		if st, b = m.do("GET", p, nil, nil); st == 200 {
			fmt.Fprintf(os.Stdout, "  %s lists the operator's scenario: %v\n", p, strings.Contains(string(b), "clinic"))
		}
	}
}

func TestAddRun(t *testing.T) {
	s, err := storage.Open(os.Getenv("DB"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.AddRun(
		storage.RunRecord{
			StartedAt:   time.Now(),
			Duration:    time.Minute,
			Interface:   "v0",
			ConfigName:  "the-old-run",
			DeviceCount: 1,
		},
	); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
}
