package protocols

import (
	"time"

	"github.com/gopacket/gopacket/layers"
)

// The reverse sender. It paces each test at the device's download rate; the
// window, loss recovery and retransmission timeout are tcpSender's.
const (
	// iperf3SendInterval is how often the sender runs.
	iperf3SendInterval = time.Millisecond
	// iperf3SendBurst bounds the bytes a late run may send at once.
	iperf3SendBurst = 64 << 10
	// iperf3SenderStall ends a reverse test whose client has sent nothing,
	// not even an ACK, for this long: it is gone, or was never there.
	iperf3SenderStall = 3 * time.Second
	// bytesPerMbps converts the authored rate in megabits to bytes.
	bytesPerMbps = 1e6 / 8
)

// iperf3Burst is what the sender sends to one test's client.
type iperf3Burst struct {
	route    tcpRoute
	segments []tcpSegment
}

// sendIPerf3 sends a burst of segments to a test's client.
func (h *TCPHandler) sendIPerf3(serial int, burst iperf3Burst) {
	h.sendSegments(serial, burst.route, burst.segments, "iPerf3")
}

// runIPerf3Sender sends reverse tests' data until none is running or the
// stack stops. One sender serves every test of the handler.
func (h *TCPHandler) runIPerf3Sender() {
	h.runPump(&h.iperf3Sending, iperf3SendInterval, h.pumpIPerf3, h.iperf3.sending)
}

// pumpIPerf3 sends what the reverse tests have due at now and reports
// whether any is still running.
func (h *TCPHandler) pumpIPerf3(now time.Time) bool {
	bursts, running := h.iperf3.tick(now)
	for _, burst := range bursts {
		h.sendIPerf3(0, burst)
	}

	return running
}

// sending reports whether a reverse test is running.
func (s *iperf3Server) sending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, test := range s.tests {
		if test.reverse && test.state == iperf3TestRunning {
			return true
		}
	}

	return false
}

// tick returns the data each running reverse test has due at now and
// reports whether any is still running.
func (s *iperf3Server) tick(now time.Time) ([]iperf3Burst, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var bursts []iperf3Burst
	running := false
	for _, test := range s.tests {
		if !test.reverse || test.state != iperf3TestRunning {
			continue
		}
		if now.Sub(test.lastSeen) > iperf3SenderStall {
			s.finish(test)
			continue
		}
		running = true
		if segments := test.send(now, s.filler); len(segments) > 0 {
			bursts = append(bursts, iperf3Burst{route: test.route, segments: segments})
		}
	}

	return bursts, running
}

// send returns the segments the rate and the client's windows allow at now,
// one stream after another so parallel streams share the rate.
func (t *iperf3Test) send(now time.Time, filler []byte) []tcpSegment {
	t.budget = min(t.budget+t.rate*now.Sub(t.lastSend).Seconds(), iperf3SendBurst)
	t.lastSend = now
	for _, conn := range t.data {
		conn.expire(now)
	}
	var out []tcpSegment
	for more := true; more; {
		more = false
		for i, conn := range t.data {
			switch {
			case float64(conn.mss) > t.budget:
				continue
			case conn.resend:
				conn.resend = false
				out = append(out, conn.segmentAt(t.dataKeys[i], conn.unacked, filler))
			case conn.windowFull():
				continue
			default:
				out = append(out, conn.next(t.dataKeys[i], filler, now))
			}
			t.budget -= float64(conn.mss)
			more = true
		}
	}

	return out
}

// next is the data segment at serverNext.
func (c *iperf3Conn) next(key streamKey, filler []byte, now time.Time) tcpSegment {
	segment := c.segment(key, c.serverNext, filler)
	c.advance(c.mss, now)

	return segment
}

// segmentAt is the data segment at seq, sent again.
func (c *iperf3Conn) segmentAt(key streamKey, seq uint32, filler []byte) tcpSegment {
	c.countResend(seq)

	return c.segment(key, seq, filler)
}

func (c *iperf3Conn) segment(key streamKey, seq uint32, filler []byte) tcpSegment {
	return tcpSegment{tcp: &layers.TCP{
		SrcPort: layers.TCPPort(key.server.Port()), DstPort: layers.TCPPort(key.client.Port()),
		Seq: seq, Ack: c.clientNext, ACK: true, Window: tcpWindowSize,
	}, payload: filler[:c.mss]}
}

// acknowledged takes the client's ACK of a stream the server sends on.
func (c *iperf3Conn) acknowledged(tcp *layers.TCP, length int, now time.Time) {
	if !c.acknowledge(tcp, length, now) {
		return
	}
	c.lastSeen = now
	if c.test != nil {
		c.test.lastSeen = now
	}
}
