package main

import (
	"strings"
	"testing"
)

// TestGenerateDefaultIPEdgeCases tests edge cases for IP generation.
func TestGenerateDefaultIPEdgeCases(t *testing.T) {
	tests := []struct {
		name      string
		subnet    string
		deviceNum int
		wantStart string
	}{
		{"no mask", "192.168.1.0", 1, "192.168.1."},
		{"only slash", "/24", 1, "192.168.1."},
		{"IPv6 address", "2001:db8::/32", 1, "192.168.1."},
		{"large device number overflow", "192.168.1.0/24", 250, "192.168."},
		{"zero device number", "10.0.0.0/24", 0, "10.0.0.10"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := generateDefaultIP(tt.subnet, tt.deviceNum)
			if !strings.HasPrefix(result, tt.wantStart) {
				t.Errorf(
					"generateDefaultIP(%q, %d) = %q, want prefix %q",
					tt.subnet,
					tt.deviceNum,
					result,
					tt.wantStart,
				)
			}
		})
	}
}

// TestGenerateDefaultMACEdgeCases tests edge cases for MAC generation.
func TestGenerateDefaultMACEdgeCases(t *testing.T) {
	tests := []struct {
		name      string
		deviceNum int
		expected  string
	}{
		{"zero", 0, "02:00:00:00:00:00"},
		{"max byte", 255, "02:00:00:00:00:ff"},
		{"overflow wraps", 256, "02:00:00:00:00:100"},
		{"large number", 4095, "02:00:00:00:00:fff"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := generateDefaultMAC(tt.deviceNum)
			if result != tt.expected {
				t.Errorf("generateDefaultMAC(%d) = %q, want %q", tt.deviceNum, result, tt.expected)
			}
		})
	}
}
