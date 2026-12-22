package logging_test

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"

	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

func TestServiceFileKeepsEarlierLines(t *testing.T) {
	dataDir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"first start\n", "second start\n"} {
		file, openErr := logging.OpenServiceFile(dataDir, securedir.Options{})
		if openErr != nil {
			t.Fatal(openErr)
		}
		if _, err = file.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
		if err = file.Close(); err != nil {
			t.Fatal(err)
		}
	}

	path := filepath.Join(dataDir, "logs", "niac.log")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "first start\nsecond start\n" {
		t.Errorf("log = %q, want both starts", got)
	}
	if runtime.GOOS == "windows" {
		return // CI's Windows service job checks the ACL.
	}
	for _, private := range []string{path, filepath.Dir(path)} {
		info, statErr := os.Stat(private)
		if statErr != nil {
			t.Fatal(statErr)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s has mode %v, want it private", private, info.Mode())
		}
	}
}

func TestUseSlogKeepsTheLevel(t *testing.T) {
	var out bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	logging.InitColors(false)
	logging.UseSlog()
	t.Cleanup(func() {
		slog.SetDefault(previous)
		logging.SetOutput(nil)
		logging.SetErrorOutput(nil)
	})

	logging.Infof("listening")
	logging.Warningf("slow")
	logging.Errorf("broken")

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3:\n%s", len(lines), out.String())
	}
	for i, want := range []string{"level=INFO msg=listening", "level=WARN msg=slow", "level=ERROR msg=broken"} {
		if !strings.Contains(lines[i], want) || !strings.HasPrefix(lines[i], "time=") {
			t.Errorf("line %d = %q, want a time and %q", i, lines[i], want)
		}
	}
}
