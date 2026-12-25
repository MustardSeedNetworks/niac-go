package logging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mattn/go-isatty"
)

func resetColors(t *testing.T) {
	t.Helper()
	t.Setenv("NO_COLOR", "")
	t.Cleanup(func() {
		SetOutput(nil)
		SetErrorOutput(nil)
		InitColors(false)
	})
}

func TestALogFileGetsNoColorCodes(t *testing.T) {
	resetColors(t)
	path := filepath.Join(t.TempDir(), "niac.log")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	SetOutput(f)
	SetErrorOutput(f)
	InitColors(true)

	Errorf("line")
	Warningf("line")
	Successf("line")
	Infof("line")
	Debugf("line")
	Protocolf("ARP", "line")
	Devicef("router", "line")
	for _, kind := range []string{"error", "warning", "success", "info", "protocol", "device", "debug"} {
		Infof("%s", "line "+strings.ReplaceAll(Sprintf(kind, "text"), "\x1b", "CODE"))
	}
	for _, colorOf := range []func(string) string{
		ErrorString, WarningString, SuccessString, InfoString, ProtocolString, DeviceString,
	} {
		Infof("%s", "line "+strings.ReplaceAll(colorOf("text"), "\x1b", "CODE"))
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(string(got), "line"); lines != 20 {
		t.Errorf("%d lines, want 20", lines)
	}
	if strings.Contains(string(got), "\x1b") || strings.Contains(string(got), "CODE") {
		t.Errorf("the log file has color codes:\n%q", got)
	}
}

// Each output is judged by itself, and NO_COLOR wins on a terminal too.
func TestATerminalGetsColorCodes(t *testing.T) {
	resetColors(t)
	terminal, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no terminal to open here: %v", err)
	}
	defer terminal.Close()
	if !isatty.IsTerminal(terminal.Fd()) {
		t.Skip("/dev/ptmx counts as a terminal only on Linux")
	}
	file, err := os.Create(filepath.Join(t.TempDir(), "niac.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	InitColors(true)
	if !colored(terminal) || colored(file) {
		t.Errorf("colored: terminal %v, file %v; want true, false", colored(terminal), colored(file))
	}
	SetOutput(terminal)
	if !strings.Contains(InfoString("text"), "\x1b") {
		t.Error("a string for a terminal has no color")
	}
	t.Setenv("NO_COLOR", "1")
	InitColors(true)
	if colored(terminal) {
		t.Error("NO_COLOR is ignored")
	}
}
