package snmp

import (
	"strings"
	"testing"
)

func TestAnInvalidRecordingLineIsNotQuoted(t *testing.T) {
	_, err := parseSnmprecLine("1.3.6.1.6.3.18.1.1.1.2.1 planted")
	if err == nil || strings.Contains(err.Error(), "planted") {
		t.Errorf("error = %v, want one without the line's text", err)
	}
}
