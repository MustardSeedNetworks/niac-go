package protocols

import (
	"bytes"
	"io"
	"net"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
)

// A client that sends faster than the service reads is not cut off: what finds
// no room is not acknowledged, and is taken when the client sends it again.
func TestSessionTakesABurstOfSmallSegments(t *testing.T) {
	const size, step = 60_000, 100
	stack := webStack(t, 0)
	device := &stack.config.Devices[0]
	table := newTCPSessionTable(stack)
	read, received := make(chan struct{}), make(chan []byte, 1)
	service := func(connection net.Conn) {
		<-read
		data, _ := io.ReadAll(connection)
		received <- data
	}
	flow := tcpFlow{client: net.ParseIP("10.0.0.10"), server: net.ParseIP("10.0.0.1")}
	// send puts one segment into the session and returns the last answer.
	send := func(tcp *layers.TCP) *layers.TCP {
		t.Helper()
		tcp.SrcPort, tcp.DstPort, tcp.Window = 40000, TCPPortHTTP, tcpWindowSize
		client := replyEthernetIdentity{source: net.HardwareAddr{2, 0, 0, 0, 0, 9}, destination: device.MACAddress}
		frame, err := tcpFrame(device, client, flow.client, flow.server, tcp, tcp.Payload)
		if err != nil {
			t.Fatal(err)
		}
		packet, err := ParsePacket(frame, 1)
		if err != nil {
			t.Fatal(err)
		}
		table.handle(packet, flow, tcp, device, func() (tcpService, error) { return service, nil })
		var answer *layers.TCP
		for len(stack.sendQueue) > 0 {
			reply := gopacket.NewPacket((<-stack.sendQueue).Buffer, layers.LayerTypeEthernet, gopacket.Default)
			answer, _ = reply.Layer(layers.LayerTypeTCP).(*layers.TCP)
		}
		return answer
	}

	synAck := send(&layers.TCP{SYN: true, Seq: 99})
	send(&layers.TCP{ACK: true, Seq: 100, Ack: synAck.Seq + 1})
	want := bytes.Repeat([]byte("0123456789"), size/10)
	burst := func(from uint32) uint32 {
		acknowledged := from
		for offset := int(from - 100); offset < size; offset += step {
			segment := &layers.TCP{ACK: true, Seq: 100 + uint32(offset), Ack: synAck.Seq + 1}
			segment.Payload = want[offset : offset+step]
			answer := send(segment)
			if answer == nil || answer.RST {
				t.Fatalf("segment at %d: %+v", offset, answer)
			}
			acknowledged = answer.Ack
		}
		return acknowledged
	}
	next := burst(100)
	if next == 100 || next == 100+size {
		t.Fatalf("acknowledged up to %d of a burst that the service does not read", next)
	}
	close(read)
	deadline := time.Now().Add(10 * time.Second)
	for next != 100+size && time.Now().Before(deadline) {
		next = burst(next)
	}
	send(&layers.TCP{ACK: true, FIN: true, Seq: next, Ack: synAck.Seq + 1})
	select {
	case data := <-received:
		if !bytes.Equal(data, want) {
			t.Errorf("the service read %d bytes, want %d", len(data), size)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the service did not get the whole request")
	}
}
