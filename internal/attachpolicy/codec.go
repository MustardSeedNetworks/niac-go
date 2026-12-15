// SPDX-License-Identifier: BUSL-1.1

package attachpolicy

import (
	"slices"

	"github.com/MustardSeedNetworks/foundation/pkg/ifpolicy"

	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// Transition decides how policy joins existing, which may name any interface.
// Direct owns the whole interface, so it replaces every other mode and they
// replace a direct. An access policy holds one VLAN, so a new VLAN moves it.
// A trunk widens to the union of its VLANs rather than dropping any, so the
// sessions on the VLANs it already carried keep their approval. Access beside
// trunk is the native VLAN and replaces nothing.
func Transition(existing []Policy, policy Policy) ifpolicy.Approval[Policy] {
	approval := ifpolicy.Approval[Policy]{Result: policy}
	for _, current := range existing {
		if current.Interface != policy.Interface {
			continue
		}
		switch {
		case Format(current) == Format(approval.Result):
		case current.Mode == fabric.ModeDirect || policy.Mode == fabric.ModeDirect:
			approval.Replaced = append(approval.Replaced, current)
		case current.Mode == policy.Mode && policy.Mode == fabric.ModeTrunk:
			approval.Result.AllowedVLANs = unionVLANs(current.AllowedVLANs, approval.Result.AllowedVLANs)
			if Format(approval.Result) != Format(current) {
				approval.Replaced = append(approval.Replaced, current)
			}
		case current.Mode == policy.Mode:
			approval.Replaced = append(approval.Replaced, current)
		}
	}
	return approval
}

func unionVLANs(a, b []uint16) []uint16 {
	union := slices.Concat(a, b)
	slices.Sort(union)
	return slices.Compact(union)
}

// Codec is niac's grammar as foundation's ifpolicy reads it: one policy per
// line in the --attachment-policy syntax, contradictions refused, and
// approvals reconciled the way [Transition] decides.
type Codec struct{}

var _ ifpolicy.Codec[Policy] = Codec{}

// Parse reads one policy line.
func (Codec) Parse(text string) (Policy, error) { return Parse(text) }

// Format is the policy's canonical line.
func (Codec) Format(policy Policy) string { return Format(policy) }

// Interface is the host interface the policy approves.
func (Codec) Interface(policy Policy) string { return policy.Interface }

// Validate rejects policies that contradict each other.
func (Codec) Validate(policies []Policy) error { return Validate(policies) }

// Transition is [Transition].
func (Codec) Transition(existing []Policy, policy Policy) ifpolicy.Approval[Policy] {
	return Transition(existing, policy)
}
