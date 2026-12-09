// SPDX-License-Identifier: BUSL-1.1

package approvehelper

import (
	"strings"
	"testing"
)

func TestReadRequest(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr string
	}{
		{name: "one line", input: "eth0=direct\n", want: "eth0=direct"},
		{name: "only the first line counts", input: "eth0=direct\neth1=direct\n", want: "eth0=direct"},
		{name: "no newline", input: "eth0=direct", wantErr: "newline-terminated"},
		{name: "oversize", input: strings.Repeat("a", maxRequestBytes+1), wantErr: "longer than"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := readRequest(strings.NewReader(tt.input))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}
