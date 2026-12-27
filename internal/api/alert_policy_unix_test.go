//go:build !windows

package api

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestAPipeInPlaceOfTheDataFolderIsRefused(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	if err := syscall.Mkfifo(dataDir, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := SavedAlertWebhook(dataDir)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a pipe was taken for the data folder")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("reading the alert settings waits for the pipe's other end")
	}
}
