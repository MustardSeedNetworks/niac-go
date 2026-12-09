package main

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
)

type fakeApprover struct {
	policies   []cliclient.AttachmentPolicy
	approveErr error
	approved   []cliclient.AttachmentPolicy
}

func (f *fakeApprover) AttachmentPolicies(context.Context) ([]cliclient.AttachmentPolicy, error) {
	return f.policies, nil
}

func (f *fakeApprover) ApproveAttachment(_ context.Context, policy cliclient.AttachmentPolicy) error {
	if f.approveErr != nil {
		return f.approveErr
	}
	f.approved = append(f.approved, policy)
	return nil
}

func TestApproveInterfaceForStart(t *testing.T) {
	noTerminal := func(string) (bool, bool) { return false, false }
	answer := func(yes bool) approvalPrompt { return func(string) (bool, bool) { return yes, true } }
	forbidden := fmt.Errorf("refused: %w", cliclient.ErrForbidden)
	tests := []struct {
		name         string
		options      simulationCLIOptions
		existing     []cliclient.AttachmentPolicy
		ask          approvalPrompt
		approveErr   error
		wantApproved []cliclient.AttachmentPolicy
		wantCode     apierr.Code
		wantErr      string
	}{
		{
			name: "an approved interface is left alone", options: simulationCLIOptions{iface: "en10"},
			existing: []cliclient.AttachmentPolicy{{Interface: "en10", Mode: "direct"}}, ask: noTerminal,
		},
		{
			name:         "--approve-interface approves direct",
			options:      simulationCLIOptions{iface: "en10", approveInterface: true},
			ask:          noTerminal,
			wantApproved: []cliclient.AttachmentPolicy{{Interface: "en10", Mode: "direct"}},
		},
		{
			name: "--approve-interface keeps the start's access VLAN",
			options: simulationCLIOptions{
				iface: "en10", approveInterface: true, mode: "access", accessVLAN: 200,
			},
			ask:          noTerminal,
			wantApproved: []cliclient.AttachmentPolicy{{Interface: "en10", Mode: "access", AccessVLAN: 200}},
		},
		{
			name: "a binding the interface's approval does not cover is approved",
			options: simulationCLIOptions{
				iface: "en10", approveInterface: true, mode: "trunk", accessVLAN: 201,
			},
			existing: []cliclient.AttachmentPolicy{{Interface: "en10", Mode: "access", AccessVLAN: 200}},
			ask:      noTerminal,
			wantApproved: []cliclient.AttachmentPolicy{
				{Interface: "en10", Mode: "trunk", AllowedVLANs: []uint16{201}},
			},
		},
		{
			name:    "a covered trunk VLAN is left alone",
			options: simulationCLIOptions{iface: "en10", mode: "trunk", accessVLAN: 201},
			existing: []cliclient.AttachmentPolicy{
				{Interface: "en10", Mode: "trunk", AllowedVLANs: []uint16{200, 201}},
			},
			ask: noTerminal,
		},
		{
			name: "yes at the prompt approves", options: simulationCLIOptions{iface: "en10"},
			ask: answer(true), wantApproved: []cliclient.AttachmentPolicy{{Interface: "en10", Mode: "direct"}},
		},
		{
			name:    "no at the prompt starts nothing",
			options: simulationCLIOptions{iface: "en10"},
			ask:     answer(false),
			wantErr: "was not approved",
		},
		{
			name: "a script without the flag gets a typed refusal", options: simulationCLIOptions{iface: "en10"},
			ask: noTerminal, wantCode: apierr.InterfaceNotApproved,
		},
		{
			name:    "a non-admin token is told to ask an administrator",
			options: simulationCLIOptions{iface: "en10", approveInterface: true}, ask: noTerminal,
			approveErr: forbidden, wantCode: apierr.PermissionDenied,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			daemon := &fakeApprover{policies: tt.existing, approveErr: tt.approveErr}
			options := tt.options
			err := approveInterfaceForStart(t.Context(), daemon, &options, tt.ask)
			assertApprovalResult(t, err, tt.wantCode, tt.wantErr)
			if fmt.Sprint(daemon.approved) != fmt.Sprint(tt.wantApproved) {
				t.Fatalf("approved = %v, want %v", daemon.approved, tt.wantApproved)
			}
			if len(tt.wantApproved) == 1 && options.mode != tt.wantApproved[0].Mode {
				t.Errorf("start mode = %q, want the approved %q", options.mode, tt.wantApproved[0].Mode)
			}
		})
	}
}

// assertApprovalResult checks err is a typed refusal with a hint (code), an
// error saying text, or nil when neither is wanted.
func assertApprovalResult(t *testing.T, err error, code apierr.Code, text string) {
	t.Helper()
	switch {
	case code != "":
		refusal, ok := apierr.As(err)
		if !ok || refusal.Code != code || refusal.Hint == "" {
			t.Fatalf("err = %v, want %s with a hint", err, code)
		}
	case text != "":
		if err == nil || !strings.Contains(err.Error(), text) {
			t.Fatalf("err = %v, want containing %q", err, text)
		}
	case err != nil:
		t.Fatalf("err = %v", err)
	}
}
