package main

import (
	"errors"
	"strings"
	"testing"
)

func TestPrepare(t *testing.T) {
	const vendor = ".1.3.6.1.4.1.318.1.1.26.4.3.1.5.1 = INTEGER: 42\n"
	tests := []struct {
		name       string
		recording  string
		source     packSource
		wantErr    error
		contains   []string
		notContain []string
	}{
		{
			name: "cuts identity, credentials and neighbours; keeps vendor data",
			recording: ".1.3.6.1.2.1.1.5.0 = STRING: \"dc01-pdu\"\n" +
				".1.3.6.1.6.3.15.1.2.2.1.3.1 = STRING: \"admin\"\n" +
				".1.0.8802.1.1.2.1.4.1.1.9.1 = STRING: \"core-sw\"\n" +
				vendor,
			source: packSource{device: "Test unit 1, firmware 2"},
			contains: []string{
				"# Source: captured\n# Device: Test unit 1, firmware 2, sanitized capture\n",
				"= INTEGER: 42",
			},
			notContain: []string{"dc01-pdu", "admin", "core-sw"},
		},
		{
			name:       "applies the source's own cuts",
			recording:  vendor + ".1.3.6.1.4.1.318.1.1.12.1.6.0 = STRING: \"ZA1234567890\"\n",
			source:     packSource{device: "Test unit 1, firmware 2", cuts: []string{"1.3.6.1.4.1.318.1.1.12.1.6"}},
			contains:   []string{"= INTEGER: 42"},
			notContain: []string{"ZA1234567890"},
		},
		{
			name: "admits only the source's kept subtrees",
			recording: vendor + ".1.3.6.1.4.1.9.9.109.1.1.1.1.5.1 = Gauge32: 7\n" +
				".1.3.6.1.4.1.9.9.276.1.1.1.1.1.4 = INTEGER: 2\n",
			source: packSource{
				device: "Test unit 1, firmware 2",
				keep:   []string{"1.3.6.1.4.1.318.1", "1.3.6.1.4.1.9.9.109"},
			},
			contains:   []string{"= INTEGER: 42", ".1.3.6.1.4.1.9.9.109.1.1.1.1.5.1 = Gauge32: 7"},
			notContain: []string{"9.9.276"},
		},
		{
			name:      "renames the site's own names in values",
			recording: vendor + ".1.3.6.1.4.1.318.1.1.26.9.4.3.1.3.1 = STRING: \"SRV-OPSHOST11\"\n",
			source: packSource{
				device:  "Test unit 1, firmware 2",
				renames: map[string]string{"SRV-OPSHOST11": "server-11"},
			},
			contains:   []string{"\"server-11\""},
			notContain: []string{"OPSHOST"},
		},
		{
			name:      "refuses a recording the cuts empty",
			recording: ".1.3.6.1.2.1.1.5.0 = STRING: \"x\"\n",
			source:    packSource{device: "Test unit 1, firmware 2"},
			wantErr:   errEmptyAfterCut,
		},
		{
			name:      "refuses key material the cuts leave",
			recording: vendor + ".1.3.6.1.4.1.318.1.1.26.9.1.1.0 = STRING: \"-----BEGIN RSA PRIVATE KEY-----\"\n",
			source:    packSource{device: "Test unit 1, firmware 2"},
			wantErr:   errNotSafe,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := prepare([]byte(tt.recording), tt.source)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			assertWalkText(t, string(got), tt.contains, tt.notContain)
		})
	}
}

func assertWalkText(t *testing.T, walk string, contains, notContain []string) {
	t.Helper()
	for _, want := range contains {
		if !strings.Contains(walk, want) {
			t.Errorf("prepared walk lacks %q:\n%s", want, walk)
		}
	}
	for _, unwanted := range notContain {
		if strings.Contains(walk, unwanted) {
			t.Errorf("prepared walk still carries %q:\n%s", unwanted, walk)
		}
	}
}

func TestRenameLongestNameFirstAndValuesOnly(t *testing.T) {
	walk := ".1.3.6.1.4.1.1.0 = STRING: \"SRV-HOST1 SRV-HOST12\"\n# SRV-HOST1 in a comment\n"
	got := string(rename([]byte(walk), map[string]string{"SRV-HOST1": "a", "SRV-HOST12": "b"}))
	want := ".1.3.6.1.4.1.1.0 = STRING: \"a b\"\n# SRV-HOST1 in a comment\n"
	if got != want {
		t.Errorf("rename = %q, want %q", got, want)
	}
}
