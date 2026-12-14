// SPDX-License-Identifier: BUSL-1.1

package approvehelper

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
)

// Peer is the process on the other end of the socket, as the kernel reports it.
type Peer struct {
	UID uint32
	PID int32
}

// Recorder is the helper's side: what it trusts and where it writes.
type Recorder struct {
	// PolicyPath is the file approvals go to; attachpolicy.DefaultPath() in
	// the installed helper.
	PolicyPath string
	// Trust is whose files PolicyPath may be; attachpolicy.OperatorTrust() in
	// the installed helper.
	Trust attachpolicy.Trust
	// AllowedUID is the only peer uid whose requests are considered.
	AllowedUID uint32
	// Interfaces lists this host's interface names.
	Interfaces func() ([]string, error)
}

// Serve answers one connection: it reads the request, decides it, writes the
// reply and returns both for the caller to log. The request line is returned
// as read, so a log shows what was asked even when it was refused.
func (r Recorder) Serve(conn *net.UnixConn) (Peer, string, Reply) {
	if err := conn.SetDeadline(time.Now().Add(exchangeTimeout)); err != nil {
		return Peer{}, "", Answer(conn, Reply{Outcome: Failed, Message: "set deadline: " + err.Error()})
	}
	peer, err := peerCredentials(conn)
	if err != nil {
		return Peer{}, "", Answer(conn, Reply{Outcome: Refused, Message: "cannot identify the peer: " + err.Error()})
	}
	line, err := readRequest(conn)
	if err != nil {
		return peer, line, Answer(conn, Reply{Outcome: Invalid, Message: err.Error()})
	}
	return peer, line, Answer(conn, r.Decide(peer.UID, line))
}

// Answer writes reply as the connection's one JSON line and returns it. The
// helper answers even when it cannot start deciding, so the daemon reports
// the helper's reason rather than a dropped connection.
func Answer(conn *net.UnixConn, reply Reply) Reply {
	data, err := json.Marshal(reply)
	if err == nil {
		_, _ = conn.Write(append(data, '\n'))
	}
	return reply
}

// readRequest reads one newline-terminated line of at most maxRequestBytes.
func readRequest(conn io.Reader) (string, error) {
	reader := bufio.NewReader(io.LimitReader(conn, maxRequestBytes+1))
	line, err := reader.ReadString('\n')
	if err != nil {
		if errors.Is(err, io.EOF) && len(line) > maxRequestBytes {
			return "", fmt.Errorf("request is longer than %d bytes", maxRequestBytes)
		}
		return "", errors.New("request is not one newline-terminated line")
	}
	return strings.TrimSuffix(line, "\n"), nil
}

// Decide is the whole decision on one request from uid, independent of the
// transport.
func (r Recorder) Decide(uid uint32, line string) Reply {
	if uid != r.AllowedUID {
		return Reply{Outcome: Refused, Message: fmt.Sprintf(
			"uid %d may not edit approvals; only the %s service account may", uid, ServiceAccount)}
	}
	request, err := ParseRequest(line)
	if err != nil {
		return Reply{Outcome: Invalid, Message: err.Error()}
	}
	// What a request approves must be an interface this host has. A removal
	// approves nothing, so it may withdraw one for an interface since gone.
	if request.Verb != VerbRemove {
		names, listErr := r.Interfaces()
		if listErr != nil {
			return Reply{Outcome: Failed, Message: "list host interfaces: " + listErr.Error()}
		}
		if !slices.Contains(names, request.Policy.Interface) {
			return Reply{
				Outcome: NotFound,
				Message: fmt.Sprintf("interface %s does not exist on this host", request.Policy.Interface),
			}
		}
	}
	current, err := attachpolicy.Load(r.PolicyPath, r.Trust)
	if errors.Is(err, attachpolicy.ErrUntrusted) {
		return Reply{Outcome: Untrusted, Message: err.Error()}
	}
	if err != nil {
		return Reply{Outcome: Failed, Message: err.Error()}
	}
	switch request.Verb {
	case VerbAdd:
		return r.add(current, request.Policy)
	case VerbReplace:
		if held(current, request.Policy) {
			return Reply{
				Outcome: Present,
				Message: attachpolicy.Format(request.Policy) + " is already in " + r.PolicyPath,
			}
		}
		return r.edit(func() (attachpolicy.Approval, error) {
			return attachpolicy.Replace(r.PolicyPath, r.Trust, request.Policy)
		}, request)
	case VerbRemove:
		return r.edit(func() (attachpolicy.Approval, error) {
			return attachpolicy.Approval{}, attachpolicy.Remove(r.PolicyPath, r.Trust, request.Policy)
		}, request)
	case VerbChange:
		return r.edit(func() (attachpolicy.Approval, error) {
			return attachpolicy.Change(r.PolicyPath, r.Trust, request.Policy, request.To)
		}, request)
	}
	return Reply{Outcome: Invalid, Message: "unknown verb " + string(request.Verb)}
}

func (r Recorder) add(current []attachpolicy.Policy, policy attachpolicy.Policy) Reply {
	entry := attachpolicy.Format(policy)
	if err := attachpolicy.Validate(attachpolicy.Merge(current, []attachpolicy.Policy{policy})); err != nil {
		return Reply{Outcome: Conflict, Message: err.Error()}
	}
	added, err := attachpolicy.Add(r.PolicyPath, r.Trust, policy)
	if err != nil {
		return Reply{Outcome: Failed, Message: err.Error()}
	}
	if !added {
		return Reply{Outcome: Present, Message: entry + " is already in " + r.PolicyPath}
	}
	return Reply{Outcome: Added, Message: "added " + entry + " to " + r.PolicyPath}
}

// held reports whether a replace by policy would leave current as it is:
// nothing to replace, and the result already approved.
func held(current []attachpolicy.Policy, policy attachpolicy.Policy) bool {
	approval := attachpolicy.Transition(current, policy)
	return len(approval.Replaced) == 0 && slices.ContainsFunc(current, func(p attachpolicy.Policy) bool {
		return attachpolicy.Format(p) == attachpolicy.Format(approval.Result)
	})
}

// edit runs a replace, remove or change and names its outcome.
func (r Recorder) edit(apply func() (attachpolicy.Approval, error), request Request) Reply {
	_, err := apply()
	switch {
	case errors.Is(err, attachpolicy.ErrAbsent):
		return Reply{Outcome: Absent, Message: err.Error() + " in " + r.PolicyPath}
	case err != nil:
		return Reply{Outcome: Failed, Message: err.Error()}
	case request.Verb == VerbRemove:
		return Reply{
			Outcome: Removed,
			Message: "removed " + attachpolicy.Format(request.Policy) + " from " + r.PolicyPath,
		}
	}
	return Reply{Outcome: Changed, Message: request.Line() + " applied to " + r.PolicyPath}
}

// HostInterfaces is this host's interface names as the kernel lists them.
func HostInterfaces() ([]string, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(interfaces))
	for _, iface := range interfaces {
		names = append(names, iface.Name)
	}
	return names, nil
}
