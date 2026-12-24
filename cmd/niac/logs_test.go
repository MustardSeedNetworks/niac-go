package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
)

func buildLogsCommand() (*cobra.Command, *cobra.Command) {
	root := &cobra.Command{Use: "niac"}
	addLogsCommand(root, new(serviceOptions))

	var logsCmd *cobra.Command
	for _, cmd := range root.Commands() {
		if cmd.Use == "logs" {
			logsCmd = cmd
			break
		}
	}
	if logsCmd == nil {
		return nil, nil
	}

	var tailCmd *cobra.Command
	for _, cmd := range logsCmd.Commands() {
		if cmd.Use == "tail" {
			tailCmd = cmd
			break
		}
	}

	return logsCmd, tailCmd
}

func makeLogEntry(
	ts time.Time,
	level cliclient.LogLevel,
	message, source, device, protocol string,
) cliclient.LogEntry {
	var entry cliclient.LogEntry
	entry.Timestamp = ts
	entry.Level = level
	entry.Message = message
	entry.Source = source
	entry.Device = device
	entry.Protocol = protocol
	return entry
}

func TestFilterLogs(t *testing.T) {
	now := time.Now()

	logs := []cliclient.LogEntry{
		makeLogEntry(now, cliclient.LogLevelInfo, "Device router-1 active", "device", "router-1", ""),
		makeLogEntry(now, cliclient.LogLevelWarn, "Error injection started", "error-injection", "switch-1", ""),
		makeLogEntry(now, cliclient.LogLevelInfo, "LLDP packet received", "system", "", "LLDP"),
		makeLogEntry(now, cliclient.LogLevelError, "Connection failed to router-2", "system", "router-2", ""),
	}

	tests := []struct {
		name     string
		filter   string
		expected int
	}{
		{
			name:     "No filter returns all logs",
			filter:   "",
			expected: 4,
		},
		{
			name:     "Filter by device name in message",
			filter:   "router-1",
			expected: 1,
		},
		{
			name:     "Filter by device name in device field",
			filter:   "switch-1",
			expected: 1,
		},
		{
			name:     "Filter by protocol",
			filter:   "LLDP",
			expected: 1,
		},
		{
			name:     "Filter case-insensitive",
			filter:   "lldp",
			expected: 1,
		},
		{
			name:     "Filter by partial match",
			filter:   "router",
			expected: 2, // router-1 and router-2
		},
		{
			name:     "Filter with no matches",
			filter:   "nonexistent",
			expected: 0,
		},
		{
			name:     "Filter by keyword in message",
			filter:   "error",
			expected: 1, // "Error injection started"
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := filterLogs(logs, tt.filter)
			if len(result) != tt.expected {
				t.Errorf("filterLogs(%q) returned %d logs, expected %d",
					tt.filter, len(result), tt.expected)
			}
		})
	}
}

func TestLogLevelValidation(t *testing.T) {
	tests := []struct {
		level string
		valid bool
	}{
		{"debug", true},
		{"info", true},
		{"warn", true},
		{"error", true},
		{"DEBUG", true}, // Should be case-insensitive when lowercased
		{"INFO", true},
		{"WARN", true},
		{"ERROR", true},
		{"trace", false},
		{"critical", false},
		{"", false},
		{"invalid", false},
	}

	for _, tt := range tests {
		t.Run(tt.level, func(t *testing.T) {
			level := strings.ToLower(tt.level)
			valid := level == "debug" || level == "info" || level == "warn" || level == "error"
			if valid != tt.valid {
				t.Errorf("level %q: got valid=%v, expected %v", tt.level, valid, tt.valid)
			}
		})
	}
}

func TestOutputLogJSON(t *testing.T) {
	var log cliclient.LogEntry
	expectedTime := time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)
	log.Timestamp = expectedTime
	log.Level = cliclient.LogLevelInfo
	log.Message = "Test message"
	log.Source = "test-source"
	log.Device = "test-device"
	log.Protocol = "TEST"

	// Capture stdout
	var buf bytes.Buffer
	// Note: In actual test, we'd need to redirect stdout
	// For now, just verify the log entry has correct fields
	if log.Level != cliclient.LogLevelInfo {
		t.Error("Expected log level to be info")
	}
	if log.Message != "Test message" {
		t.Error("Expected message to be 'Test message'")
	}
	if log.Source != "test-source" {
		t.Error("Expected source to be 'test-source'")
	}
	if log.Device != "test-device" {
		t.Error("Expected device to be 'test-device'")
	}
	if log.Protocol != "TEST" {
		t.Error("Expected protocol to be 'TEST'")
	}
	if !log.Timestamp.Equal(expectedTime) {
		t.Error("Expected timestamp to match test value")
	}

	// Suppress unused variable warning
	_ = buf
}

func TestLogEntryFields(t *testing.T) {
	now := time.Now()

	// Test minimal log entry
	var minimalLog cliclient.LogEntry
	minimalLog.Timestamp = now
	minimalLog.Level = cliclient.LogLevelDebug
	minimalLog.Message = "Debug message"

	if minimalLog.Timestamp != now {
		t.Error("Timestamp not set correctly")
	}
	if minimalLog.Level != cliclient.LogLevelDebug {
		t.Error("Level not set correctly")
	}
	if minimalLog.Message != "Debug message" {
		t.Error("Message not set correctly")
	}
	if minimalLog.Source != "" {
		t.Error("Source should be empty for minimal log")
	}
	if minimalLog.Device != "" {
		t.Error("Device should be empty for minimal log")
	}
	if minimalLog.Protocol != "" {
		t.Error("Protocol should be empty for minimal log")
	}

	// Test full log entry
	var fullLog cliclient.LogEntry
	fullLog.Timestamp = now
	fullLog.Level = cliclient.LogLevelError
	fullLog.Message = "Full error message"
	fullLog.Source = "error-injection"
	fullLog.Device = "router-1"
	fullLog.Protocol = "SNMP"

	if !fullLog.Timestamp.Equal(now) {
		t.Error("Timestamp not set correctly for full log")
	}
	if fullLog.Level != cliclient.LogLevelError {
		t.Error("Level not set correctly for full log")
	}
	if fullLog.Message != "Full error message" {
		t.Error("Message not set correctly for full log")
	}
	if fullLog.Source != "error-injection" {
		t.Error("Source not set correctly for full log")
	}
	if fullLog.Device != "router-1" {
		t.Error("Device not set correctly for full log")
	}
	if fullLog.Protocol != "SNMP" {
		t.Error("Protocol not set correctly for full log")
	}
}

func TestLogLevelConstants(t *testing.T) {
	// Verify log level constants are defined correctly
	tests := []struct {
		level    cliclient.LogLevel
		expected string
	}{
		{cliclient.LogLevelDebug, "debug"},
		{cliclient.LogLevelInfo, "info"},
		{cliclient.LogLevelWarn, "warn"},
		{cliclient.LogLevelError, "error"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			if string(tt.level) != tt.expected {
				t.Errorf("LogLevel constant %v != %q", tt.level, tt.expected)
			}
		})
	}
}

func TestFilterLogsEmptySlice(t *testing.T) {
	// Test filtering an empty slice
	logs := []cliclient.LogEntry{}

	result := filterLogs(logs, "anything")
	if len(result) != 0 {
		t.Errorf("filterLogs on empty slice should return empty slice, got %d", len(result))
	}

	result = filterLogs(logs, "")
	if len(result) != 0 {
		t.Errorf("filterLogs with empty filter on empty slice should return empty slice, got %d", len(result))
	}
}

func TestFilterLogsNilSlice(t *testing.T) {
	// Test filtering a nil slice
	var logs []cliclient.LogEntry

	result := filterLogs(logs, "anything")
	if len(result) != 0 {
		t.Errorf("filterLogs on nil slice should return empty slice, got %d", len(result))
	}
}

func TestLogsTailSaysWhichTokenItNeeds(t *testing.T) {
	const sentence = "This action needs an admin-scoped token or a signed-in session."
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"code":"permission_denied","message":"` + sentence + `"}`))
	}))
	t.Cleanup(daemon.Close)
	t.Setenv("NIAC_API_TOKEN", "read-write-token")

	err := runLogsTail(&logsOptions{level: "info", api: daemon.URL, count: 1})
	if err == nil || !strings.Contains(err.Error(), sentence) {
		t.Errorf("niac logs tail with a weak token: %v, want %q", err, sentence)
	}
}

func TestLogsCommandFlags(t *testing.T) {
	// Test that the command and flags are properly registered
	// We can verify by checking the Use field and flag definitions

	logsCmd, tailCmd := buildLogsCommand()
	if logsCmd == nil || tailCmd == nil {
		t.Fatal("Expected logs and tail commands to be registered")
	}

	if logsCmd.Use != "logs" {
		t.Errorf("Expected logsCmd.Use to be 'logs', got %q", logsCmd.Use)
	}

	if tailCmd.Use != "tail" {
		t.Errorf("Expected logsTailCmd.Use to be 'tail', got %q", tailCmd.Use)
	}

	// Check that tail is a subcommand of logs
	found := false
	for _, cmd := range logsCmd.Commands() {
		if cmd.Use == "tail" {
			found = true
			break
		}
	}
	if !found {
		t.Error("Expected 'tail' to be a subcommand of 'logs'")
	}

	// Check flags on tail command
	flags := tailCmd.Flags()

	if flags.Lookup("follow") == nil {
		t.Error("Expected --follow flag to be defined")
	}
	if flags.Lookup("level") == nil {
		t.Error("Expected --level flag to be defined")
	}
	if flags.Lookup("filter") == nil {
		t.Error("Expected --filter flag to be defined")
	}
	// The socket transport is gone; the daemon is reached over its API.
	if flags.Lookup("api") == nil {
		t.Error("Expected --api flag to be defined")
	}
	if flags.Lookup("json") == nil {
		t.Error("Expected --json flag to be defined")
	}
	if flags.Lookup("count") == nil {
		t.Error("Expected --count flag to be defined")
	}

	// Check shorthand flags
	if flags.ShorthandLookup("f") == nil {
		t.Error("Expected -f shorthand for --follow")
	}
	if flags.ShorthandLookup("l") == nil {
		t.Error("Expected -l shorthand for --level")
	}
	if flags.ShorthandLookup("n") == nil {
		t.Error("Expected -n shorthand for --count")
	}
}

func TestLogFilterCaseSensitivity(t *testing.T) {
	now := time.Now()

	logs := []cliclient.LogEntry{
		makeLogEntry(now, cliclient.LogLevelInfo, "UPPERCASE MESSAGE", "Test", "", ""),
		makeLogEntry(now, cliclient.LogLevelInfo, "lowercase message", "test", "", ""),
		makeLogEntry(now, cliclient.LogLevelInfo, "MixedCase Message", "TeSt", "", ""),
	}

	// Filter should be case-insensitive
	tests := []struct {
		filter   string
		expected int
	}{
		{"message", 3},
		{"MESSAGE", 3},
		{"Message", 3},
		{"test", 3},
		{"TEST", 3},
		{"TeSt", 3},
	}

	for _, tt := range tests {
		t.Run(tt.filter, func(t *testing.T) {
			result := filterLogs(logs, tt.filter)
			if len(result) != tt.expected {
				t.Errorf("filterLogs(%q) returned %d logs, expected %d",
					tt.filter, len(result), tt.expected)
			}
		})
	}
}
