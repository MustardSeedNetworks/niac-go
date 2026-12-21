// SPDX-License-Identifier: BUSL-1.1

package api_test

import (
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
)

func TestResolvePublicOrigin(t *testing.T) {
	tests := []struct {
		name, flag, env, want string
		wantErr               bool
	}{
		{name: "unset is the localhost default", want: ""},
		{name: "flag", flag: "https://niac.example.com:8445", want: "https://niac.example.com:8445"},
		{name: "env", env: "https://niac.example.com", want: "https://niac.example.com"},
		{
			name: "flag wins over env",
			flag: "https://a.example.com",
			env:  "https://b.example.com",
			want: "https://a.example.com",
		},
		{name: "plain http", flag: "http://niac.example.com", wantErr: true},
		{name: "IP address host", flag: "https://192.0.2.7:8445", wantErr: true},
		{name: "path", flag: "https://niac.example.com/ui", wantErr: true},
		{name: "credentials", flag: "https://u:p@niac.example.com", wantErr: true},
		{name: "port out of range", flag: "https://niac.example.com:70000", wantErr: true},
		{name: "bad env refuses too", env: "niac.example.com", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(api.PublicOriginEnv, tt.env)
			got, err := api.ResolvePublicOrigin(tt.flag)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Fatalf("ResolvePublicOrigin(%q) with env %q = %q, %v", tt.flag, tt.env, got, err)
			}
		})
	}
}
