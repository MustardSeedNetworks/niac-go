// SPDX-License-Identifier: BUSL-1.1

package attachpolicy

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// Approval is what approving one policy does to the policies its interface
// already has.
type Approval struct {
	// Result is the policy the interface holds for the approved mode
	// afterwards: the approved one, or a trunk widened to carry it.
	Result Policy
	// Replaced are the existing policies Result removes or rewrites.
	Replaced []Policy
}

// Transition decides how policy joins existing, which may name any interface.
// Direct owns the whole interface, so it replaces every other mode and they
// replace a direct. An access policy holds one VLAN, so a new VLAN moves it.
// A trunk widens to the union of its VLANs rather than dropping any, so the
// sessions on the VLANs it already carried keep their approval. Access beside
// trunk is the native VLAN and replaces nothing.
func Transition(existing []Policy, policy Policy) Approval {
	approval := Approval{Result: policy}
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

// ErrAbsent means the file does not hold the policy a removal or change names.
var ErrAbsent = errors.New("the attachment policy file does not hold that policy")

// ErrOtherInterface means a change names two interfaces: a change edits one
// interface's approval, and approving another interface is an addition.
var ErrOtherInterface = errors.New("a change keeps the interface it changes")

// Replace records policy in the file at path the way [Transition] decides,
// keeping comments, and returns what it replaced. Only the file's own lines
// can be replaced; it does not know about --attachment-policy flags.
func Replace(path string, trust Trust, policy Policy) (Approval, error) {
	var approval Approval
	err := Edit(path, trust, func(lines []string) ([]string, error) {
		var kept []string
		approval, kept = transitionLines(lines, policy)
		return kept, nil
	})
	return approval, err
}

// Remove deletes policy's line from the file at path, keeping comments and
// every other approval. It wraps [ErrAbsent] when no line holds it.
func Remove(path string, trust Trust, policy Policy) error {
	return Edit(path, trust, func(lines []string) ([]string, error) {
		return withoutEntry(lines, Format(policy))
	})
}

// Change swaps the approval from for to on the same interface, as an
// administrator editing one approval means it: from goes, then to joins what
// is left the way [Transition] decides. Unlike [Replace], a trunk narrowed
// here stays narrow. Replaced lists from first.
func Change(path string, trust Trust, from, to Policy) (Approval, error) {
	if from.Interface != to.Interface {
		return Approval{}, fmt.Errorf("%w: %s to %s", ErrOtherInterface, Format(from), Format(to))
	}
	var approval Approval
	err := Edit(path, trust, func(lines []string) ([]string, error) {
		kept, err := withoutEntry(lines, Format(from))
		if err != nil {
			return nil, err
		}
		approval, kept = transitionLines(kept, to)
		approval.Replaced = append([]Policy{from}, approval.Replaced...)
		return kept, nil
	})
	return approval, err
}

// transitionLines applies [Transition] to a file's lines.
func transitionLines(lines []string, policy Policy) (Approval, []string) {
	approval := Transition(parsedLines(lines), policy)
	entry := Format(approval.Result)
	kept := slices.DeleteFunc(lines, func(line string) bool {
		return slices.ContainsFunc(approval.Replaced, func(old Policy) bool {
			return SameEntry(line, Format(old))
		})
	})
	if !slices.ContainsFunc(kept, func(line string) bool { return SameEntry(line, entry) }) {
		kept = append(kept, entry)
	}
	return approval, kept
}

// withoutEntry is lines less the one holding entry.
func withoutEntry(lines []string, entry string) ([]string, error) {
	kept := slices.DeleteFunc(slices.Clone(lines), func(line string) bool { return SameEntry(line, entry) })
	if len(kept) == len(lines) {
		return nil, fmt.Errorf("%w: %s", ErrAbsent, entry)
	}
	return kept, nil
}

// parsedLines is every policy among lines, skipping comments and blanks.
func parsedLines(lines []string) []Policy {
	var policies []Policy
	for _, line := range lines {
		if policy, err := Parse(strings.TrimSpace(line)); err == nil {
			policies = append(policies, policy)
		}
	}
	return policies
}
