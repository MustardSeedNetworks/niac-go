package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/MustardSeedNetworks/roots/pkg/winservice"
)

const (
	helperServiceEnv = "NIAC_TEST_SERVICE"
	helperRefusalEnv = "NIAC_TEST_SERVICE_REFUSES" // it refuses to start while this file exists
	helperRefusal    = "the data directory is not private"
	helperNoUndoEnv  = "NIAC_TEST_SERVICE_NO_UNDO" // it ends as one does whose update was never undone
)

// TestServiceHelper is the service of the tests below.
func TestServiceHelper(t *testing.T) {
	name := os.Getenv(helperServiceEnv)
	if name == "" {
		t.Skip("only the service manager runs this")
	}
	err := winservice.Service{Name: name}.Run(func() (func(context.Context) error, error) {
		if _, err := os.Stat(os.Getenv(helperRefusalEnv)); err == nil {
			return nil, errors.New(helperRefusal)
		}
		if os.Getenv(helperNoUndoEnv) != "" {
			return func(context.Context) error {
				return undoNeverCameError(update.ErrUnfinished, errors.New(helperRefusal))
			}, nil
		}
		return func(ctx context.Context) error { <-ctx.Done(); return nil }, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// installHelper registers this test binary as a service with those settings.
func installHelper(t *testing.T, recovery winservice.Recovery, settings ...string) winservice.Service {
	t.Helper()
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("needs an elevated token")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("NiACStopReason%d", os.Getpid())
	service := winservice.Service{
		Name: name, DisplayName: name, Args: []string{"-test.run=^TestServiceHelper$"},
		InstallDir: filepath.Dir(exe), StartType: winservice.StartManual, Recovery: recovery,
		Environment: append(settings, helperServiceEnv+"="+name),
	}
	t.Cleanup(func() { _ = service.Uninstall() })
	if _, err = service.Install(); err != nil {
		t.Fatal(err)
	}
	return service
}

func helperStatus(t *testing.T, service winservice.Service) string {
	t.Helper()
	var out bytes.Buffer
	if err := writeServiceStatus(service, &out); err != nil {
		t.Fatal(err)
	}
	t.Logf("service status:\n%s", out.String())
	return out.String()
}

// Windows would start the service again after every other end, for as long as nobody
// finishes the update.
func TestAServiceWhoseUpdateIsNeverUndoneStaysStopped(t *testing.T) {
	recovery := winservice.Recovery{RestartDelay: time.Second, ResetPeriod: time.Minute}
	service := installHelper(t, recovery, helperNoUndoEnv+"=1")
	if err := service.Start(); err != nil && !strings.Contains(err.Error(), helperRefusal) {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		state, err := service.Status()
		if err != nil {
			t.Fatal(err)
		}
		if state == winservice.Stopped {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the service is %s and did not end", state)
		}
	}
	first := helperStatus(t, service)
	if !strings.Contains(first, "To finish it, run `niac update`") || !strings.Contains(first, helperRefusal) {
		t.Errorf("the status does not say why: %q", first)
	}
	time.Sleep(5 * time.Second) // five times the delay after which Windows would start it
	if again := helperStatus(t, service); again != first {
		t.Errorf("it was started again: %q, before it %q", again, first)
	}
}

func TestServiceStatusSaysWhyItStopped(t *testing.T) {
	refuses := filepath.Join(t.TempDir(), "refuses")
	service := installHelper(t, winservice.Recovery{}, helperRefusalEnv+"="+refuses)
	status := func() string { t.Helper(); return helperStatus(t, service) }

	err := os.WriteFile(refuses, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err = service.Start(); err == nil || !strings.Contains(err.Error(), helperRefusal) {
		t.Errorf("service start = %v, want the reason", err)
	}
	if got := status(); !strings.Contains(got, "Status:  Stopped\nReason:  ") || !strings.Contains(got, helperRefusal) {
		t.Errorf("after a refused start: %q", got)
	}

	if err = os.Remove(refuses); err != nil {
		t.Fatal(err)
	}
	if err = service.Start(); err != nil {
		t.Fatal(err)
	}
	if got := status(); strings.Contains(got, "Reason:") {
		t.Errorf("while it runs: %q", got)
	}
	if err = service.Stop(); err != nil {
		t.Fatal(err)
	}
	if got := status(); !strings.Contains(got, "Stopped") || strings.Contains(got, "Reason:") {
		t.Errorf("after a good start and a stop: %q", got)
	}
}

func TestWhereToSeeTheReason(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"read":                {nil, ""},
		"no service":          {fmt.Errorf("%w: NiAC", winservice.ErrNotInstalled), ""},
		"not as this account": {fmt.Errorf("connect: %w", windows.ERROR_ACCESS_DENIED), "Only an administrator can see"},
		"another fault":       {errors.New("the registry is damaged"), "the registry is damaged"},
	} {
		got := whereReason(tc.err)
		if !strings.Contains(got, tc.want) || (tc.want == "") != (got == "") {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
		if got != "" && !strings.Contains(got, "`niac service status`") {
			t.Errorf("%s: %q names no command", name, got)
		}
	}
}
