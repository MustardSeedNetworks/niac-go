// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package approvehelper_test

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/approvehelper"
	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// serveOnce listens at a temporary socket, serves one connection with
// recorder, and returns the socket path and what Serve saw.
func serveOnce(t *testing.T, recorder approvehelper.Recorder) (string, <-chan approvehelper.Peer) {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "approve.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	peers := make(chan approvehelper.Peer, 1)
	go func() {
		conn, acceptErr := listener.AcceptUnix()
		if acceptErr != nil {
			close(peers)
			return
		}
		defer func() { _ = conn.Close() }()
		peer, _, _ := recorder.Serve(conn)
		peers <- peer
	}()
	return socket, peers
}

func TestSendOverTheSocket(t *testing.T) {
	uid := safeconv.Uint32(os.Getuid())
	policy := fabric.PhysicalAttachmentPolicy{Interface: "lo", Mode: fabric.ModeAccess, AccessVLAN: 200}
	tests := []struct {
		name       string
		allowedUID uint32
		want       approvehelper.Outcome
	}{
		{name: "the service account is recorded", allowedUID: uid, want: approvehelper.Added},
		{name: "any other account is refused", allowedUID: uid + 1, want: approvehelper.Refused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), attachpolicy.FileName)
			socket, peers := serveOnce(t, approvehelper.Recorder{
				PolicyPath: path, Trust: attachpolicy.ProcessTrust(), AllowedUID: tt.allowedUID,
				Interfaces: approvehelper.HostInterfaces,
			})
			reply, err := approvehelper.Send(
				t.Context(),
				socket,
				approvehelper.Request{Verb: approvehelper.VerbAdd, Policy: policy},
			)
			if err != nil {
				t.Fatal(err)
			}
			if reply.Outcome != tt.want {
				t.Fatalf("outcome = %s (%s), want %s", reply.Outcome, reply.Message, tt.want)
			}
			if peer := <-peers; peer.UID != uid || peer.PID != safeconv.Int32(os.Getpid()) {
				t.Fatalf("peer = %+v, want uid %d pid %d", peer, uid, os.Getpid())
			}
			_, statErr := os.Stat(path)
			if recorded := statErr == nil; recorded != (tt.want == approvehelper.Added) {
				t.Fatalf("file exists = %v after %s", recorded, reply.Outcome)
			}
		})
	}
}

func TestSendWithoutAHelper(t *testing.T) {
	_, err := approvehelper.Send(t.Context(), filepath.Join(t.TempDir(), "missing.sock"), approvehelper.Request{
		Verb: approvehelper.VerbAdd, Policy: fabric.PhysicalAttachmentPolicy{Interface: "lo", Mode: fabric.ModeDirect},
	})
	if !errors.Is(err, approvehelper.ErrUnavailable) {
		t.Fatalf("err = %v, want approvehelper.ErrUnavailable", err)
	}
}

// A helper instance that dies before answering (a failed start, a setup
// error before Serve) closes the connection with no reply: that is an error,
// not ErrUnavailable, so the daemon points at the helper's journal.
func TestSendToAHelperThatClosesWithoutAReply(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "approve.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		if conn, acceptErr := listener.AcceptUnix(); acceptErr == nil {
			_ = conn.Close()
		}
	}()
	_, err = approvehelper.Send(t.Context(), socket, approvehelper.Request{
		Verb: approvehelper.VerbAdd, Policy: fabric.PhysicalAttachmentPolicy{Interface: "lo", Mode: fabric.ModeDirect},
	})
	if err == nil || errors.Is(err, approvehelper.ErrUnavailable) {
		t.Fatalf("err = %v, want a no-reply error that is not ErrUnavailable", err)
	}
}
