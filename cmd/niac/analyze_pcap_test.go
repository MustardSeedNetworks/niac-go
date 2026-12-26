package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnalyzePcapSaysThatAFileIsDamaged(t *testing.T) {
	whole, err := os.ReadFile("../../internal/capture/testdata/mixed.pcapng")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "cut.pcapng")
	if err = os.WriteFile(path, whole[:len(whole)-1], 0o600); err != nil {
		t.Fatal(err)
	}
	for format, want := range map[string]string{
		"text": "Packets: 2\nThe file is damaged after packet 2; the rest is missing.\n",
		"json": `"damagedAfter": 2`,
		"yaml": "damagedAfter: 2\n",
	} {
		output := captureStdout(t, func() {
			if runErr := runAnalyzePcap([]string{path}, &analyzePcapOptions{outputFormat: format}); runErr != nil {
				t.Error(runErr)
			}
		})
		if !strings.Contains(output, want) {
			t.Errorf("%s output = %q, want %q in it", format, output, want)
		}
	}
}
