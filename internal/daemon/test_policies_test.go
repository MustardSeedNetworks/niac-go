package daemon

import "github.com/MustardSeedNetworks/niac-go/internal/fabric"

// directPolicies approves a direct binding on each interface, as an operator
// approves the NICs a daemon may use. Every start needs an approved binding,
// flat scenarios included, and one policy per interface lets a start that
// names no mode take it from the policy.
func directPolicies(interfaces ...string) []fabric.PhysicalAttachmentPolicy {
	policies := make([]fabric.PhysicalAttachmentPolicy, 0, len(interfaces))
	for _, name := range interfaces {
		policies = append(policies, fabric.PhysicalAttachmentPolicy{Interface: name, Mode: fabric.ModeDirect})
	}
	return policies
}
