// SPDX-License-Identifier: BUSL-1.1

package approvehelper

import (
	"fmt"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
)

// Verb is what a request asks the helper to do to the policy file.
type Verb string

const (
	// VerbAdd appends one approval; it refuses one that contradicts the file.
	VerbAdd Verb = "add"
	// VerbReplace records an approval the way attachpolicy.Transition
	// decides, replacing what it contradicts.
	VerbReplace Verb = "replace"
	// VerbRemove withdraws one approval.
	VerbRemove Verb = "remove"
	// VerbChange swaps one approval for another on the same interface.
	VerbChange Verb = "change"
)

// Request is one line on the socket: a verb and the policies it names, in
// the policy file's own syntax. It carries no path: the helper only ever
// edits the file it was started for.
type Request struct {
	Verb   Verb
	Policy attachpolicy.Policy
	// To is the policy a change ends with; unused by every other verb.
	To attachpolicy.Policy
}

// Line is the request's canonical wire form, without the newline.
func (r Request) Line() string {
	line := string(r.Verb) + " " + attachpolicy.Format(r.Policy)
	if r.Verb == VerbChange {
		line += " " + attachpolicy.Format(r.To)
	}
	return line
}

// ParseRequest reads one request line. It accepts only the canonical form
// Line writes, and a change only within one interface, so what the helper
// logs is exactly what it did.
func ParseRequest(line string) (Request, error) {
	fields := strings.Split(line, " ")
	want := 2
	if Verb(fields[0]) == VerbChange {
		want = 3
	}
	switch Verb(fields[0]) {
	case VerbAdd, VerbReplace, VerbRemove, VerbChange:
	default:
		return Request{}, fmt.Errorf("request %q does not start with add, replace, remove or change", line)
	}
	if len(fields) != want {
		return Request{}, fmt.Errorf("request %q is not %q followed by %d policies", line, fields[0], want-1)
	}
	request := Request{Verb: Verb(fields[0])}
	var err error
	if request.Policy, err = attachpolicy.Parse(fields[1]); err != nil {
		return Request{}, err
	}
	if request.Verb == VerbChange {
		if request.To, err = attachpolicy.Parse(fields[2]); err != nil {
			return Request{}, err
		}
		if request.To.Interface != request.Policy.Interface {
			return Request{}, fmt.Errorf("request %q changes one interface into another", line)
		}
		if attachpolicy.Format(request.To) == attachpolicy.Format(request.Policy) {
			return Request{}, fmt.Errorf("request %q changes nothing", line)
		}
	}
	if canonical := request.Line(); canonical != line {
		return Request{}, fmt.Errorf("request %q is not in canonical form %q", line, canonical)
	}
	return request, nil
}
