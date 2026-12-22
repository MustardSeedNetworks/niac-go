package main

import (
	"testing"
)

// TestMapDeviceType tests device type mapping.
func TestMapDeviceType(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"1", "router"},
		{"2", "switch"},
		{"3", "access-point"},
		{"4", "server"},
		{"5", "workstation"},
		{"6", "firewall"},
	}

	for _, tt := range tests {
		result := mapDeviceType(tt.input)
		if result != tt.expected {
			t.Errorf("mapDeviceType(%s) = %s, want %s", tt.input, result, tt.expected)
		}
	}
}

// TestGenerateDefaultIP tests IP address generation.
func TestGenerateDefaultIP(t *testing.T) {
	tests := []struct {
		subnet    string
		deviceNum int
		expected  string
	}{
		{"192.168.1.0/24", 1, "192.168.1.11"},
		{"192.168.1.0/24", 5, "192.168.1.15"},
		{"10.0.0.0/24", 10, "10.0.0.20"},
		{"172.16.0.0/16", 3, "172.16.0.13"},
		// Invalid subnet should use default
		{"invalid", 1, "192.168.1.11"},
		{"", 1, "192.168.1.11"},
	}

	for _, tt := range tests {
		result := generateDefaultIP(tt.subnet, tt.deviceNum)
		if result != tt.expected {
			t.Errorf("generateDefaultIP(%s, %d) = %s, want %s",
				tt.subnet, tt.deviceNum, result, tt.expected)
		}
	}
}

// TestGenerateDefaultMAC tests MAC address generation.
func TestGenerateDefaultMAC(t *testing.T) {
	tests := []struct {
		deviceNum int
		expected  string
	}{
		{1, "02:00:00:00:00:01"},
		{15, "02:00:00:00:00:0f"},
		{255, "02:00:00:00:00:ff"},
	}

	for _, tt := range tests {
		result := generateDefaultMAC(tt.deviceNum)
		if result != tt.expected {
			t.Errorf("generateDefaultMAC(%d) = %s, want %s",
				tt.deviceNum, result, tt.expected)
		}
	}
}
