package protocols

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

const (
	rtspVersion              = "RTSP/1.0"
	rtspNoSession            = 454
	rtspUnsupportedTransport = 461
	rtspMaxTarget            = 2048
)

var errRTSPRequest = errors.New("not an RTSP request")

// newRTSPServer describes one H.264 stream (RFC 2326) and sends no video: a
// client that wants to play it learns that no transport is supported.
func newRTSPServer(stack *Stack) *connectionServer {
	return &connectionServer{
		tcpSessionTable: newTCPSessionTable(stack),
		answer: func(client net.Conn, more func(), _ layers.TCPPort, device *config.Device) error {
			address, _, err := net.SplitHostPort(client.LocalAddr().String())
			if err != nil {
				return err
			}
			return serveRTSP(client, more, device.Name, address)
		},
	}
}

func serveRTSP(client io.ReadWriter, more func(), name, address string) error {
	limit := &io.LimitedReader{R: client}
	reader := textproto.NewReader(bufio.NewReader(limit))
	for {
		limit.N = maxServiceRequest
		request, err := readRTSP(reader)
		if limit.N <= 0 {
			return errRequestTooLong
		}
		if err != nil {
			return err
		}
		more()
		if _, err = io.WriteString(client, request.answer(name, address)); err != nil {
			return err
		}
	}
}

type rtspRequest struct {
	method, target, version string
	header                  textproto.MIMEHeader
}

func readRTSP(reader *textproto.Reader) (*rtspRequest, error) {
	line, err := reader.ReadLine()
	if err != nil {
		return nil, err
	}
	method, rest, found := strings.Cut(line, " ")
	target, version, complete := strings.Cut(rest, " ")
	if !found || !complete || !strings.HasPrefix(version, "RTSP/") {
		return nil, errRTSPRequest
	}
	header, err := reader.ReadMIMEHeader()
	if _, malformed := errors.AsType[textproto.ProtocolError](err); malformed {
		return nil, errRTSPRequest // the original error quotes the line, which can be a login
	}
	if err != nil {
		return nil, err
	}
	if length := header.Get("Content-Length"); length != "" {
		size, sizeErr := strconv.ParseUint(length, 10, 16)
		if sizeErr != nil {
			return nil, errRTSPRequest
		}
		if _, err = io.CopyN(io.Discard, reader.R, int64(size)); err != nil {
			return nil, err
		}
	}
	return &rtspRequest{method, target, version, header}, nil
}

func (r *rtspRequest) answer(name, address string) string {
	status, reason, header, body := http.StatusOK, "OK", "", ""
	number, err := strconv.ParseUint(r.header.Get("CSeq"), 10, 32)
	sequence := fmt.Sprintf("CSeq: %d\r\n", number)
	if err != nil {
		sequence = ""
	}
	switch {
	case err != nil || len(r.target) > rtspMaxTarget || strings.ContainsFunc(r.target, unicode.IsControl):
		status, reason = http.StatusBadRequest, "Bad Request"
	case r.version != rtspVersion:
		status, reason = http.StatusHTTPVersionNotSupported, "RTSP Version Not Supported"
	case r.method == http.MethodOptions:
		header = "Public: OPTIONS, DESCRIBE, SETUP, TEARDOWN, PLAY, PAUSE\r\n"
	case r.method == "DESCRIBE":
		body = rtspDescription(name, address)
		header = fmt.Sprintf("Content-Base: %s/\r\nContent-Type: application/sdp\r\nContent-Length: %d\r\n",
			strings.TrimSuffix(r.target, "/"), len(body))
	case r.method == "SETUP":
		status, reason = rtspUnsupportedTransport, "Unsupported Transport"
	case r.method == "PLAY" || r.method == "PAUSE" || r.method == "TEARDOWN":
		status, reason = rtspNoSession, "Session Not Found"
	default:
		status, reason = http.StatusNotImplemented, "Not Implemented"
	}
	return fmt.Sprintf("%s %d %s\r\n%sDate: %s\r\nServer: %s\r\n%s\r\n%s", rtspVersion, status, reason,
		sequence, time.Now().UTC().Format(http.TimeFormat), name, header, body)
}

// rtspDescription is the session description (RFC 4566) of the stream.
func rtspDescription(name, address string) string {
	family, everywhere := "IP4", "0.0.0.0"
	if strings.Contains(address, ":") {
		family, everywhere = "IP6", "::"
	}
	return strings.Join([]string{
		"v=0", "o=- 1 1 IN " + family + " " + address, "s=" + name,
		"c=IN " + family + " " + everywhere, "t=0 0", "a=control:*",
		"m=video 0 RTP/AVP 96", "a=rtpmap:96 H264/90000", "a=fmtp:96 packetization-mode=1", "a=control:trackID=1", "",
	}, "\r\n")
}
