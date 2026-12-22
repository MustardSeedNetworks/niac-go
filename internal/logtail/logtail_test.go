// SPDX-License-Identifier: BUSL-1.1

package logtail_test

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/logtail"
)

func TestTailKeepsTheLastWholeLines(t *testing.T) {
	t.Parallel()
	var tail logtail.Tail
	const lines = 60_000
	for i := range lines {
		if _, err := fmt.Fprintf(&tail, "line %d of a log that is longer than the limit\n", i); err != nil {
			t.Fatal(err)
		}
	}

	got := tail.Bytes()
	if len(got) > logtail.Limit || len(got) < logtail.Limit/2 {
		t.Fatalf("kept %d bytes, want up to %d", len(got), logtail.Limit)
	}
	if !bytes.HasPrefix(got, []byte("line ")) {
		t.Fatalf("starts mid-line: %q", got[:20])
	}
	if want := fmt.Sprintf(
		"line %d of a log that is longer than the limit\n",
		lines-1,
	); !bytes.HasSuffix(
		got,
		[]byte(want),
	) {
		t.Fatalf("ends %q, want the last line", got[len(got)-60:])
	}
}
