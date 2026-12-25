//go:build integration

package flows_test

import (
	"context"
	"encoding/csv"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/flows"
)

// nfdump is a collector NIAC has no part in: it has to read the same flows out
// of the datagrams that were put into them.
func TestNfdumpReadsBothFormats(t *testing.T) {
	for _, tool := range []string{"nfcapd", "nfdump"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("NIAC_REQUIRE_NFDUMP") != "" {
				t.Fatal(err)
			}
			t.Skip(err)
		}
	}
	for name, format := range map[string]flows.Format{"NetFlow v9": flows.NetFlow9, "IPFIX": flows.IPFIX} {
		t.Run(name, func(t *testing.T) {
			sent := exportedFlows(600)
			end := time.Now().Truncate(time.Second)
			interval := flows.Interval{Boot: end.Add(-time.Hour), Start: end.Add(-time.Minute), End: end}
			got := collectWithNfdump(t, flows.NewEncoder(format, 7).Encode(sent, interval))
			want := make([]string, 0, len(sent))
			for _, flow := range sent {
				want = append(want, fmt.Sprintf("%s %s %d %d %d %d %d %d %d",
					flow.Source, flow.Destination, flow.SourcePort, flow.DestinationPort, flow.Protocol,
					flow.Input, flow.Output, flow.Packets, flow.Octets,
				))
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("nfdump read %d flows, not the %d sent; first %q, want %q",
					len(got), len(want), slices.Concat(got, []string{""})[0], want[0])
			}
		})
	}
}

func collectWithNfdump(t *testing.T, datagrams [][]byte) []string {
	t.Helper()
	reserved, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := reserved.LocalAddr().String()
	_ = reserved.Close()
	_, port, _ := net.SplitHostPort(address)

	directory := t.TempDir()
	var log strings.Builder
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	collector := exec.CommandContext(ctx, "nfcapd", "-b", "127.0.0.1", "-p", port, "-w", directory)
	collector.Stdout, collector.Stderr = &log, &log
	if err = collector.Start(); err != nil {
		t.Fatal(err)
	}
	// nfcapd says nothing once it listens.
	time.Sleep(2 * time.Second)
	connection, err := net.Dial("udp4", address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = connection.Close() }()
	for _, datagram := range datagrams {
		if _, err = connection.Write(datagram); err != nil {
			t.Fatalf("send to nfcapd: %v", err)
		}
		time.Sleep(time.Millisecond)
	}
	time.Sleep(time.Second)
	_ = collector.Process.Signal(os.Interrupt)
	_ = collector.Wait()

	files, _ := filepath.Glob(filepath.Join(directory, "nfcapd.*"))
	if len(files) != 1 {
		t.Fatalf("nfcapd wrote %v\n%s", files, log.String())
	}
	output, err := exec.CommandContext(ctx, "nfdump", "-r", files[0], "-q", "-N", "-6", "-o",
		"fmt:%sa,%da,%sp,%dp,%pr,%in,%out,%pkt,%byt").Output()
	if err != nil {
		t.Fatalf("nfdump: %v", err)
	}
	return nfdumpFlows(t, string(output))
}

// nfdumpFlows brings nfdump's columns into the form of the flows sent.
func nfdumpFlows(t *testing.T, output string) []string {
	t.Helper()
	reader := csv.NewReader(strings.NewReader(output))
	reader.TrimLeadingSpace = true
	rows, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("%v in nfdump's output:\n%s", err, output)
	}
	protocols := map[string]int{"TCP": 6, "UDP": 17}
	result := make([]string, 0, len(rows))
	for _, row := range rows {
		for index := range row {
			row[index] = strings.TrimSpace(row[index])
		}
		protocol, named := protocols[row[4]]
		if !named {
			protocol, _ = strconv.Atoi(row[4])
		}
		row[4] = strconv.Itoa(protocol)
		result = append(result, strings.Join(row, " "))
	}
	return result
}
