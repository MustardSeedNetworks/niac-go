package protocols

import (
	"time"

	"github.com/gopacket/gopacket/layers"
)

// The send side of a connection the simulator streams data on: a reverse
// iperf3 test's data streams and an FTP data connection. It keeps no more in
// flight than the peer's window. Three duplicate ACKs resend the segment the
// peer lacks and, until everything sent before them is acknowledged, the
// next one on each partial ACK (NewReno, RFC 6582); a retransmission timeout
// sends again from the first byte the peer has not acknowledged.
const (
	// tcpRetransmitTimeout is RFC 6298's RTO for a sender with no round-trip
	// estimate. The simulator's own receive path can hold an ACK back for
	// well over Linux's 200 ms minimum, which would fire spuriously.
	tcpRetransmitTimeout = time.Second
	// tcpDuplicateACKs is the fast-retransmit threshold.
	tcpDuplicateACKs = 3
)

// tcpSender is the sequence space a server sends data in.
type tcpSender struct {
	serverNext uint32 // sequence number of our next byte
	mss        uint32 // the largest segment the peer accepts
	window     uint32 // the peer's receive window in bytes

	first        uint32 // our first data byte
	unacked      uint32 // the first byte the peer has not acknowledged
	sent         uint32 // one past the highest byte sent
	duplicates   int    // duplicate ACKs in a row
	retransmits  int    // segments sent again
	lastProgress time.Time
	recovering   bool   // resending what three duplicate ACKs reported lost
	recover      uint32 // recovery ends once the peer acknowledges this
	resend       bool   // the segment at unacked is due again
}

// start makes serverNext the first data byte.
func (s *tcpSender) start(now time.Time) {
	s.first, s.unacked, s.sent = s.serverNext, s.serverNext, s.serverNext
	s.lastProgress = now
}

// expire goes back to the first unacknowledged byte when nothing in flight
// has been acknowledged for a retransmission timeout.
func (s *tcpSender) expire(now time.Time) {
	if s.sent != s.unacked && now.Sub(s.lastProgress) > tcpRetransmitTimeout {
		s.serverNext, s.lastProgress = s.unacked, now
		s.recovering, s.resend = false, false
	}
}

// windowFull reports whether one more full segment would exceed the peer's
// window.
func (s *tcpSender) windowFull() bool {
	return s.serverNext-s.unacked+s.mss > s.window
}

// advance accounts for length sequence numbers sent at serverNext.
func (s *tcpSender) advance(length uint32, now time.Time) {
	if s.serverNext == s.unacked && s.sent == s.unacked {
		s.lastProgress = now // the first byte in flight starts the timer
	}
	s.countResend(s.serverNext)
	s.serverNext += length
	if seqBefore(s.sent, s.serverNext) {
		s.sent = s.serverNext
	}
}

// countResend counts a segment at seq as a retransmission when that data has
// been sent before.
func (s *tcpSender) countResend(seq uint32) {
	if seqBefore(seq, s.sent) {
		s.retransmits++
	}
}

// acknowledge takes the peer's ACK on a segment carrying length bytes and
// reports whether it acknowledged anything in flight. New data acknowledged
// restarts the timer and, in recovery, a partial ACK marks the next missing
// segment due; the third duplicate starts recovery.
func (s *tcpSender) acknowledge(tcp *layers.TCP, length int, now time.Time) bool {
	switch {
	case !tcp.ACK || seqBefore(s.sent, tcp.Ack) || seqBefore(tcp.Ack, s.unacked):
		return false
	case seqBefore(s.unacked, tcp.Ack):
		s.unacked, s.duplicates, s.lastProgress = tcp.Ack, 0, now
		if seqBefore(s.serverNext, s.unacked) {
			s.serverNext = s.unacked
		}
		if s.recovering {
			s.recovering = seqBefore(s.unacked, s.recover)
			s.resend = s.recovering
		}
	case tcp.Ack == s.unacked && length == 0 && s.sent != s.unacked:
		s.duplicates++
		if s.duplicates == tcpDuplicateACKs && !s.recovering {
			s.recovering, s.recover, s.resend = true, s.sent, true
		}
	}

	return true
}

// seqBefore reports whether sequence number a comes before b, modulo 2^32.
func seqBefore(a, b uint32) bool {
	return a != b && b-a < 1<<31
}
