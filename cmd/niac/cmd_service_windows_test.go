//go:build windows

package main

import "testing"

func TestAddServiceCommand(t *testing.T) {
	root, services := newTestRoot()
	addServiceCommand(root, services)

	if findSubcommand(root, "service") == nil {
		t.Fatal("Expected service command to be registered")
	}
}
