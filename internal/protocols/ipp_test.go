package protocols

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

func ippRequest(version byte, operation uint16, attributes ...ippAttribute) []byte {
	request := binary.BigEndian.AppendUint16([]byte{version, 0}, operation)
	request = append(request, 0, 0, 0, 9, ippOperationGroup)
	request = ippAppend(request, []ippAttribute{
		{ippCharset, "attributes-charset", []string{"utf-8"}},
		{ippLanguage, "attributes-natural-language", []string{"en"}},
	})
	return append(ippAppend(request, attributes), ippEndOfGroups)
}

func printerDevice() *config.Device {
	return &config.Device{
		Name: "prn-1", Type: "printer", MACAddress: net.HardwareAddr{2, 0, 0, 0, 0, 1},
		IPAddresses:     []net.IP{net.ParseIP("10.0.0.1"), net.ParseIP("2001:db8::1")},
		JetDirectConfig: &config.JetDirectConfig{Enabled: true, PJLID: "HP LaserJet MFP M634"},
		Services:        []string{converter.ServiceIPP},
	}
}

// askPrinter posts an IPP request the way CUPS does, which sends the body only
// once the printer has asked for it.
func askPrinter(t *testing.T, client net.Conn, body []byte) (*http.Response, []byte) {
	t.Helper()
	send := func(data string) {
		if _, err := io.WriteString(client, data); err != nil {
			t.Fatal(err)
		}
	}
	reader := bufio.NewReader(client)
	receive := func() (*http.Response, []byte) {
		response, err := http.ReadResponse(reader, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		content, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response, content
	}
	send("POST /ipp/print HTTP/1.1\r\nHost: x\r\nContent-Type: application/ipp\r\nContent-Length: " +
		strconv.Itoa(len(body)) + "\r\nExpect: 100-continue\r\n\r\n")
	if interim, _ := receive(); interim.StatusCode != http.StatusContinue {
		t.Fatalf("status %d for the headers", interim.StatusCode)
	}
	send(string(body))
	return receive()
}

func TestPrinterDescribesItselfOverIPP(t *testing.T) {
	request := ippRequest(2, ippGetPrinter, ippAttribute{
		ippKeyword, "requested-attributes",
		[]string{"printer-uri-supported", "printer-make-and-model", "printer-state"},
	})
	for _, server := range []string{"10.0.0.1:631", "[2001:db8::1]:631"} {
		stack := NewStack(nil, &config.Config{Devices: []config.Device{*printerDevice()}}, logging.NewDebugConfig(0))
		response, answer := askPrinter(t, webClient(t, stack, server), request)
		if got := response.Header.Get("Content-Type"); got != ippContentType {
			t.Fatalf("content type %q", got)
		}
		if want := []byte{2, 0, 0, 0, 0, 0, 0, 9}; !slices.Equal(answer[:ippHeaderSize], want) {
			t.Errorf("header % x, want % x", answer[:ippHeaderSize], want)
		}
		text := string(answer)
		for _, want := range []string{"ipp://" + server + "/ipp/print", "HP LaserJet MFP M634", "printer-state"} {
			if !strings.Contains(text, want) {
				t.Errorf("the answer lacks %q", want)
			}
		}
		if strings.Contains(text, "queued-job-count") {
			t.Error("the answer has an attribute that was not asked for")
		}
	}
}

func TestIPPRefusals(t *testing.T) {
	address := &net.TCPAddr{IP: net.IPv4(10, 0, 0, 1), Port: 631}
	const printJob = 0x0002
	for name, test := range map[string]struct {
		request []byte
		path    string
		status  uint16
	}{
		"print job":     {ippRequest(1, printJob), ippPath, ippOperationNotHandled},
		"version 3":     {ippRequest(3, ippGetPrinter), ippPath, ippVersionNotHandled},
		"another path":  {ippRequest(1, ippGetPrinter), "/printers/x", ippNotFound},
		"no attributes": {[]byte{1, 1, 0, 11, 0, 0, 0, 9, ippEndOfGroups}, ippPath, ippBadRequest},
		"no charset":    {[]byte{1, 1, 0, 11, 0, 0, 0, 9, ippOperationGroup, ippEndOfGroups}, ippPath, ippBadRequest},
		"cut off":       {ippRequest(1, ippGetPrinter)[:20], ippPath, ippBadRequest},
		"empty":         {nil, ippPath, ippBadRequest},
	} {
		answer := ippAnswer(test.request, test.path, printerDevice(), address, 1)
		if got := binary.BigEndian.Uint16(answer[2:]); got != test.status {
			t.Errorf("%s: status %04x, want %04x", name, got, test.status)
		}
		if _, err := ippAttributes(answer[ippHeaderSize:]); err != nil {
			t.Errorf("%s: the answer is malformed: %v", name, err)
		}
	}
}

func FuzzIPPRequest(f *testing.F) {
	f.Add(ippRequest(2, ippGetPrinter))
	f.Add(ippRequest(1, ippGetPrinter, ippAttribute{ippKeyword, "requested-attributes", []string{"all", "x"}}))
	address, device := &net.TCPAddr{IP: net.IPv4(10, 0, 0, 1), Port: 631}, printerDevice()
	f.Fuzz(func(t *testing.T, data []byte) {
		answer := ippAnswer(data, ippPath, device, address, 1)
		if _, err := ippAttributes(answer[ippHeaderSize:]); err != nil {
			t.Fatalf("answer to % x is malformed: %v", data, err)
		}
	})
}
