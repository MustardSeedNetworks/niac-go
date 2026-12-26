package corpusreplay_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/corpusreplay"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
)

const acceptedHeader = "path,column,value,reason\n"

// TestAcceptedResultReplacesTheBaseline is the list's whole purpose: a result
// changed on purpose no longer counts as drift, and going back to the old one
// does.
func TestAcceptedResultReplacesTheBaseline(t *testing.T) {
	t.Parallel()
	rows := []corpusreplay.Row{
		{Path: "a.walk", Baseline: map[string]string{"bulk_checks": "94"}},
		{Path: "b.walk", Baseline: map[string]string{"bulk_checks": "94"}},
	}
	accepted := acceptedHeader + "a.walk,bulk_checks,95,one more row\nnot-here.walk,bulk_checks,1,another catalog\n"
	if err := corpusreplay.ApplyAccepted(rows, accepted); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		row   corpusreplay.Row
		bulk  int
		drift int
	}{
		{rows[0], 95, 0},
		{rows[0], 94, 1},
		{rows[1], 94, 0},
		{rows[1], 95, 1},
	} {
		receipt := snmp.ReplayReceipt{BulkChecks: tc.bulk}
		if drift := corpusreplay.Compare(tc.row.Baseline, receipt, false); len(drift) != tc.drift {
			t.Errorf("%s with %d bulk checks: drift %q, want %d", tc.row.Path, tc.bulk, drift, tc.drift)
		}
	}
}

// TestLegacyRecordingIsAcceptedByHash keeps the names of the private legacy
// recordings out of the public list and out of the public log.
func TestLegacyRecordingIsAcceptedByHash(t *testing.T) {
	t.Parallel()
	const path = "legacy/set/Printer_192_0_2_1.walk"
	rows := []corpusreplay.Row{{Path: path, Baseline: map[string]string{"bulk_checks": "94"}}}

	err := corpusreplay.ApplyAccepted(rows, acceptedHeader+path+",bulk_checks,95,one more row\n")
	if !errors.Is(err, corpusreplay.ErrAccepted) || strings.Contains(err.Error(), "Printer") {
		t.Errorf("by name: error = %v, want ErrAccepted without the name", err)
	}

	sum := sha256.Sum256([]byte(path))
	key := "sha256:" + hex.EncodeToString(sum[:])
	if err = corpusreplay.ApplyAccepted(rows, acceptedHeader+key+",bulk_checks,95,one more row\n"); err != nil {
		t.Fatal(err)
	}
	if got := rows[0].Baseline["bulk_checks"]; got != "95" {
		t.Errorf("by hash: baseline = %s, want 95", got)
	}
}

func TestAcceptedResultThatDoesNotApplyIsAnError(t *testing.T) {
	t.Parallel()
	for name, accepted := range map[string]string{
		"unknown column":       acceptedHeader + "a.walk,bulk_check,95,typo\n",
		"same as qualified":    acceptedHeader + "a.walk,bulk_checks,94,nothing changed\n",
		"no reason":            acceptedHeader + "a.walk,bulk_checks,95,\n",
		"missing reason field": "path,column,value\na.walk,bulk_checks,95\n",
		"empty":                "",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rows := []corpusreplay.Row{{Path: "a.walk", Baseline: map[string]string{"bulk_checks": "94"}}}
			if err := corpusreplay.ApplyAccepted(rows, accepted); !errors.Is(err, corpusreplay.ErrAccepted) {
				t.Errorf("error = %v, want ErrAccepted", err)
			}
		})
	}
}
