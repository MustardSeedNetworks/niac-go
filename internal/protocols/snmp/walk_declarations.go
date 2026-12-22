package snmp

import (
	"bytes"
	"fmt"

	"github.com/MustardSeedNetworks/niac-go/internal/mibfacts"
)

// WalkFinding is one binding of a walk that contradicts the MIB module
// defining it.
type WalkFinding struct {
	mibfacts.Finding

	// Entry is the binding's position in the walk.
	Entry int
}

// CheckWalkDeclarations compares every binding with what the standard MIB
// modules declare: syntax, range, access and INDEX clause. checked counts the
// bindings a standard module defines; the rest, vendor objects mostly, were
// not judged.
//
// A finding does not make a walk unusable. Real agents break their MIBs, and a
// faithful capture records it, so this never blocks a replay.
func CheckWalkDeclarations(entries []WalkEntry) ([]WalkFinding, int, error) {
	facts, err := mibfacts.Standard()
	if err != nil {
		return nil, 0, fmt.Errorf("load MIB facts: %w", err)
	}

	var findings []WalkFinding
	checked := 0
	for position, entry := range entries {
		broken, known := facts.Check(entry.OID, entry.Type, entry.Value)
		if known {
			checked++
		}
		for _, finding := range broken {
			findings = append(findings, WalkFinding{Finding: finding, Entry: position})
		}
	}

	return findings, checked, nil
}

// declarationIssues reports a walk's MIB findings against the line each
// binding starts on. It works from parsed bindings, not raw lines, because a
// Hex-STRING or quoted value can wrap and its length is part of the check.
func declarationIssues(content []byte) ([]ValidationIssue, error) {
	walk, err := parseWalkText(bytes.NewReader(content))
	if err != nil {
		return nil, err
	}
	findings, _, err := CheckWalkDeclarations(walk.entries)
	if err != nil {
		return nil, err
	}

	issues := make([]ValidationIssue, 0, len(findings))
	for _, finding := range findings {
		entry := walk.entries[finding.Entry]
		issues = append(issues, ValidationIssue{
			Line:     walk.lines[finding.Entry],
			Severity: severityWarning,
			Message: fmt.Sprintf("%s::%s contradicts its MIB: %s",
				finding.Module, finding.Object, finding.Message),
			Original: formatCapturedEntry(entry),
			OID:      entry.OID,
		})
	}

	return issues, nil
}
