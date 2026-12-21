package daemon

import (
	"errors"
	"testing"
)

// roots httpserver serves the self-signed pair unless both halves are set, so
// half an operator pair is refused rather than silently ignored.
func TestNewDaemonRefusesHalfAnOperatorCertPair(t *testing.T) {
	tests := []struct {
		name              string
		certFile, keyFile string
		wantErr           error
	}{
		{name: "neither", wantErr: nil},
		{name: "certificate alone", certFile: "operator.crt", wantErr: ErrOperatorCertPair},
		{name: "key alone", keyFile: "operator.key", wantErr: ErrOperatorCertPair},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewDaemon(Config{StoragePath: "disabled", CertFile: tt.certFile, KeyFile: tt.keyFile})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}
