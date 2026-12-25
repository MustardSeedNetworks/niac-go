package support_test

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/support"
	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
)

// secretForms are the ways a log line can hold a secret without naming it.
func secretForms(secret string) map[string]string {
	raw := []byte(secret)
	return map[string]string{
		"text":               secret,
		"quoted":             strconv.Quote(secret),
		"base64":             base64.StdEncoding.EncodeToString(raw),
		"base64, no padding": base64.RawStdEncoding.EncodeToString(raw),
		"base64url":          base64.URLEncoding.EncodeToString(raw),
		"base64url, short":   base64.RawURLEncoding.EncodeToString(raw),
		"hex":                hex.EncodeToString(raw),
		"upper-case hex":     strings.ToUpper(hex.EncodeToString(raw)),
		"numbers":            fmt.Sprintf("%d", raw),
		"JSON numbers":       strings.ReplaceAll(fmt.Sprintf("%d", raw), " ", ","),
	}
}

func TestBundleCarriesNoSecretInAnyForm(t *testing.T) {
	const setupCode = "ABCDE-FGHJK-23456-MNPQR"
	const webhook = "https://hooks.example.net/services/T0/B1/s3cr3tpath"
	configPath, _ := writeBundleFixture(t)
	codeFile := filepath.Join(t.TempDir(), "setup-code")
	if err := os.WriteFile(codeFile, []byte(setupCode+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	token := tokenfile.NewToken()
	forms := map[string]string{
		"API token": token, "API token in an address": "/v1/" + token + "/x",
		"setup code, no dashes": strings.ReplaceAll(setupCode, "-", ""),
		"used setup code":       "ZZZZZ-FGHJK-23456-MNPQR",
	}
	for _, secret := range []string{setupCode, fixtureCommunity, fixtureAuthPassword, fixtureBearerToken, webhook} {
		for name, form := range secretForms(secret) {
			forms[secret[:5]+" "+name] = form
		}
	}
	harmless := []string{
		"niac_0.163.0_linux_amd64.tar.gz", "commit d9049691c1d3e4f5061728394a5b6c7d8e9f0a1b", "02:00:00:00:00:01",
		"8f6f8712-bdd4-4ad7-a5b7-91f4d543dcd1", "niac_packets_sent_total 12", "addr=0.0.0.0:8445",
	}
	var log strings.Builder
	for _, form := range forms {
		fmt.Fprintf(&log, "seen %s here\n", form)
	}
	log.WriteString(strings.Join(harmless, "\n") + "\n")

	var archive bytes.Buffer
	options := support.BundleOptions{
		Configs: []string{configPath}, Log: []byte(log.String()), Token: fixtureBearerToken,
		WebhookURL: webhook, SecretFiles: []string{codeFile, codeFile + "-absent"},
		Interfaces: []string{"en0 10.10.0.5/24"},
	}
	if err := support.WriteBundle(options, &archive); err != nil {
		t.Fatalf("WriteBundle: %v", err)
	}
	entries := archiveEntries(t, archive.Bytes())
	whole := strings.Join(slicesValues(entries), "\n")
	for name, form := range forms {
		if strings.Contains(whole, strings.Trim(form, `"[]=`)) {
			t.Errorf("the bundle carries: %s", name)
		}
	}
	if seen := strings.Count(entries["logs/niac.log"], "seen "); seen != len(forms) {
		t.Errorf("the log kept %d of %d lines", seen, len(forms))
	}
	for _, line := range harmless {
		if !strings.Contains(entries["logs/niac.log"], line+"\n") {
			t.Errorf("the log lost %q", line)
		}
	}
	if !strings.Contains(entries["interfaces.txt"], options.Interfaces[0]) ||
		!strings.Contains(entries["configs/office.yaml"], "02:00:00:00:00:01") ||
		strings.Contains(entries["manifest.json"], "[REDACTED]") ||
		strings.Contains(entries["manifest.json"], "unreadableSecrets") {
		t.Errorf("the bundle lost a harmless value: %v", entries)
	}
}
