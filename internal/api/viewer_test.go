// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/gopacket/gopacket/pcapgo"
	"github.com/gosnmp/gosnmp"

	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"
	"github.com/MustardSeedNetworks/niac-go/internal/api/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/api/ratelimit"
	"github.com/MustardSeedNetworks/niac-go/internal/api/sse"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
	"github.com/MustardSeedNetworks/niac-go/internal/capture/capturetest"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

const (
	viewerToken = "viewer-token"
	editorToken = "editor-token"
	adminToken  = "admin-token"

	plantedDevice    = "planted-sw"
	segmentedSession = "segmented"
	plantedWebhook   = "https://hooks.example.com/services/T0/B0/plantedwebhook"
	retiredWebhook   = "https://hooks.example.com/services/T0/B0/plantedretired"
)

// plantedScenario is completed with the directory its walk is in.
const plantedScenario = `include_path: %s
devices:
  - name: planted-sw
    type: switch
    mac: "02:00:00:00:00:01"
    ips: ["10.99.0.2"]
    properties:
      api_token: plantedproperty
    snmp_agent:
      community: plantedcommunity # was plantedcomment
      community_includes:
        - community: plantedinclude
          walk_file: planted.walk
      traps:
        enabled: true
        receivers: ["10.99.0.9:162"]
        community: plantedtrap
    snmpv3:
      enabled: true
      users:
        - username: ops
          auth_protocol: sha
          auth_password: plantedauth
          priv_protocol: aes
          priv_password: plantedpriv
    ftp:
      enabled: true
      users:
        - username: ops
          password: plantedftp
    dot1x: {shared_secret: planteddot1x}
    radius:
      clients: [{address: 10.99.0.2, shared_secret: plantedradius}]
      users: [{username: alice, password: plantedsignin}]
`

// scenarioSecrets are the credentials in plantedScenario's fields.
func scenarioSecrets() []string {
	return []string{
		"plantedproperty", "plantedcommunity", "plantedinclude", "plantedtrap",
		"plantedauth", "plantedpriv", "plantedftp", "planteddot1x", "plantedradius",
		"plantedsignin", "plantedsegment", "plantedsegmentproperty",
	}
}

func plantedSecrets() []string {
	return slices.Concat(scenarioSecrets(), usmSecrets(),
		[]string{"plantedcomment", "plantedwebhook", "plantedretired"})
}

// credentialServer holds a credential everywhere NIAC can: a running scenario,
// the library, the alert policy, the log, and captured packets.
func credentialServer(t *testing.T) *Server {
	t.Helper()
	// Saves confine the files a scenario names to resolved storage paths.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	server := NewServer(ServerConfig{
		DataDir: t.TempDir(), CertDir: t.TempDir(), LibraryRoot: root, Version: "test",
	})
	t.Cleanup(server.csrf.Stop)
	walk := filepath.Join(server.library.SubDir(library.KindWalks), "planted.walk")
	planted := fmt.Sprintf(plantedScenario, filepath.Dir(walk))
	configPath := filepath.Join(server.library.SubDir(library.KindNetworks), "running.yaml")
	for path, content := range map[string]string{
		walk: ".1.3.6.1.2.1.1.5.0 = STRING: planted-sw\n", configPath: planted,
	} {
		if err = os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, _, err := config.LoadYAMLManaged(configPath, []string{root})
	if err != nil {
		t.Fatal(err)
	}
	server.daemon = &preflightDaemon{}
	unlimited := func() *ratelimit.Limiter { return ratelimit.New(1_000_000, 1_000_000) }
	server.rateLimiter, server.writeLimiter, server.walkLimiter = unlimited(), unlimited(), unlimited()
	server.fileLimiter, server.uploadLimiter, server.authLimiter = unlimited(), unlimited(), unlimited()
	server.SetTokens([]tokenstore.ScopedToken{
		{Value: viewerToken, Scope: tokenstore.ScopeReadOnly},
		{Value: editorToken, Scope: tokenstore.ScopeReadWrite},
		{Value: adminToken, Scope: tokenstore.ScopeAdmin},
	})
	if err = server.openAccount(); err != nil {
		t.Fatal(err)
	}
	server.updateAlertConfig(AlertConfig{PacketsThreshold: 5, WebhookURL: plantedWebhook})
	server.cfg.SupportBundle = func(library string, out io.Writer) error {
		log := fmt.Sprintf("level=ERROR msg=\"Alert webhook request failed\" error=\"Post \\\"%s\\\": timeout\"\n"+
			"level=ERROR msg=\"request failed\" error=\"POST %s: timeout\"\n", retiredWebhook, plantedWebhook)
		return support.WriteLibraryBundle(
			support.BundleOptions{Log: []byte(log), WebhookURL: plantedWebhook}, library, out)
	}

	if err = server.library.WriteNetwork("planted", planted); err != nil {
		t.Fatal(err)
	}
	broken := strings.Replace(planted, "users:", "users: plantedftp\n      was:", 1)
	if err = server.library.WriteNetwork("broken", broken); err != nil {
		t.Fatal(err)
	}
	if _, err = server.library.CreateDraft("planted", planted); err != nil {
		t.Fatal(err)
	}

	stack := protocols.NewStack(nil, cfg, logging.NewDebugConfig(0))
	server.UpdateSimulation(stack, cfg, configPath, "lo0", nil)
	for _, frame := range plantedFrames(t) {
		server.simulations["default"].capture.OnPacket("rx", plantedPacket(frame))
	}
	runSegmented(t, server, root)
	analysis, err := capture.Analyze(plantedPcap(t), "planted.pcap")
	if err != nil {
		t.Fatal(err)
	}
	server.pcapCache.Set("planted", analysis)

	return server
}

// runSegmented starts a second scenario whose devices are under a segment.
func runSegmented(t *testing.T, server *Server, root string) {
	t.Helper()
	const text = `segments:
  - tag: 10
    devices:
      - name: segment-sw
        type: switch
        mac: "02:00:00:00:00:02"
        ips: ["10.98.0.2"]
        properties: {api_token: plantedsegmentproperty}
        snmp_agent: {community: plantedsegment}
`
	path := filepath.Join(server.library.SubDir(library.KindNetworks), "segmented.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := config.LoadYAMLManaged(path, []string{root})
	if err != nil {
		t.Fatal(err)
	}
	stack := protocols.NewStack(nil, cfg, logging.NewDebugConfig(0))
	server.UpdateSimulationSession(segmentedSession, stack, cfg, path, "lo1", nil)
}

// plantedFrames are a GET with the device's community, one with a community no
// scenario holds, and an FTP login.
func plantedFrames(t *testing.T) [][]byte {
	t.Helper()
	return [][]byte{
		plantedFrame(t, &layers.UDP{SrcPort: 40000, DstPort: 161}, snmpGet(t, "plantedcommunity")),
		plantedFrame(t, &layers.UDP{SrcPort: 40000, DstPort: 161}, snmpGet(t, "plantedcomment")),
		plantedFrame(t, &layers.TCP{SrcPort: 40001, DstPort: 21, PSH: true, ACK: true}, []byte("PASS plantedftp\r\n")),
		plantedFrame(t, &layers.UDP{SrcPort: 40000, DstPort: 161}, snmpV3("plantedengine")),
		plantedFrame(t, &layers.UDP{SrcPort: 40000, DstPort: 1162}, snmpV3("plantedengine")),
	}
}

// usmSecrets are the parts of an SNMPv3 message a password guess can be tested
// against: the digest, the salt, and more than one block of the encrypted PDU.
func usmSecrets() []string {
	return []string{"planteddigst", "plantslt", "plantedencryptedpayload"}
}

// snmpV3 is an authenticated and encrypted SNMPv3 message.
func snmpV3(engineID string) []byte {
	tlv := func(tag byte, parts ...[]byte) []byte {
		value := bytes.Join(parts, nil)
		return append([]byte{tag, byte(len(value))}, value...)
	}
	number := func(v byte) []byte { return tlv(0x02, []byte{v}) }
	text := func(v string) []byte { return tlv(0x04, []byte(v)) }
	secrets := usmSecrets()
	usm := tlv(0x30, text(engineID), number(1), number(1), text("ops"), text(secrets[0]), text(secrets[1]))

	header := tlv(0x30, number(1), number(1), text("\x03"), number(3))

	return tlv(0x30, number(3), header, tlv(0x04, usm), text(secrets[2]))
}

func snmpGet(t *testing.T, community string) []byte {
	t.Helper()
	request := gosnmp.SnmpPacket{
		Version: gosnmp.Version2c, Community: community, PDUType: gosnmp.GetRequest,
		Variables: []gosnmp.SnmpPDU{{Name: ".1.3.6.1.2.1.1.5.0", Type: gosnmp.Null}},
	}
	payload, err := request.MarshalMsg()
	if err != nil {
		t.Fatal(err)
	}

	return payload
}

func plantedFrame(t *testing.T, transport gopacket.SerializableLayer, payload []byte) []byte {
	t.Helper()
	ip := &layers.IPv4{
		Version: 4, TTL: 64, SrcIP: net.IPv4(10, 99, 0, 9).To4(), DstIP: net.IPv4(10, 99, 0, 2).To4(),
		Protocol: layers.IPProtocolUDP,
	}
	if tcp, ok := transport.(*layers.TCP); ok {
		ip.Protocol = layers.IPProtocolTCP
		if err := tcp.SetNetworkLayerForChecksum(ip); err != nil {
			t.Fatal(err)
		}
	}
	if udp, ok := transport.(*layers.UDP); ok {
		if err := udp.SetNetworkLayerForChecksum(ip); err != nil {
			t.Fatal(err)
		}
	}
	buffer := gopacket.NewSerializeBuffer()
	options := gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}
	ethernet := &layers.Ethernet{
		SrcMAC: net.HardwareAddr{2, 0, 0, 0, 0, 9}, DstMAC: net.HardwareAddr{2, 0, 0, 0, 0, 1},
		EthernetType: layers.EthernetTypeIPv4,
	}
	err := gopacket.SerializeLayers(buffer, options, ethernet, ip, transport, gopacket.Payload(payload))
	if err != nil {
		t.Fatal(err)
	}

	return buffer.Bytes()
}

func plantedPacket(frame []byte) *protocols.Packet {
	return &protocols.Packet{Buffer: frame, Length: len(frame), VLAN: -1, Timestamp: time.Now()}
}

func plantedPcap(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	writer := pcapgo.NewWriter(&out)
	if err := writer.WriteFileHeader(65535, layers.LinkTypeEthernet); err != nil {
		t.Fatal(err)
	}
	for _, frame := range plantedFrames(t) {
		info := gopacket.CaptureInfo{Timestamp: time.Now(), CaptureLength: len(frame), Length: len(frame)}
		if err := writer.WritePacket(info, frame); err != nil {
			t.Fatal(err)
		}
	}

	return out.Bytes()
}

// getPaths is every address to read for one GET route. A route registered as a
// prefix must say here what is under it.
func getPaths(t *testing.T, server *Server, pattern string) []string {
	t.Helper()
	under := map[string][]string{
		"/":                         {"", "index.html"},
		"/api/":                     {"no-such-route"},
		"/api/v1/config/devices/":   {plantedDevice},
		"/api/v1/device-schemas/":   {"switch"},
		"/api/v1/devices/":          {plantedDevice + "/interfaces"},
		"/api/v1/library/drafts/":   {"planted"},
		"/api/v1/library/networks/": {"planted", "broken", "segmented", "basic-network"},
		"/api/v1/pcap/":             {"planted", "planted?offset=1&limit=1"},
		"/api/v1/sessions/":         {},
	}
	for resource := range maps.Keys(server.sessionResources()) {
		under["/api/v1/sessions/"] = append(under["/api/v1/sessions/"],
			"default/"+resource, segmentedSession+"/"+resource)
	}
	queries := map[string][]string{
		"/api/v1/config/devices": {"", "?details=true&yaml=true"},
		"/api/v1/files":          {"?kind=walks", "?kind=pcaps"},
	}
	if !strings.HasSuffix(pattern, "/") {
		if variants, ok := queries[pattern]; ok {
			return prefixed(pattern, variants)
		}
		return []string{pattern}
	}
	names, ok := under[pattern]
	if !ok {
		t.Fatalf("%s serves a subtree: add what to read under it to getPaths", pattern)
	}

	return prefixed(pattern, names)
}

func prefixed(prefix string, rest []string) []string {
	out := make([]string, 0, len(rest))
	for _, item := range rest {
		out = append(out, prefix+item)
	}

	return out
}

func readAs(t *testing.T, handler http.Handler, token, path string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(
		context.WithValue(t.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8445}),
		time.Minute)
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if ctx.Err() != nil {
		t.Fatalf("GET %s did not finish: if it is a stream, test it like TestReadOnlyPacketsAreMasked", path)
	}
	body := rec.Body.Bytes()
	if archive, err := gzip.NewReader(bytes.NewReader(body)); err == nil {
		if body, err = io.ReadAll(archive); err != nil {
			t.Fatal(err)
		}
	}

	return rec.Code, fmt.Sprintf("%v\n%s", rec.Header(), body)
}

// exposed lists the secrets text carries, plain or encoded.
func exposed(text string, secrets []string) []string {
	return slices.DeleteFunc(slices.Clone(secrets), func(secret string) bool {
		return !strings.Contains(text, secret) &&
			!strings.Contains(text, hex.EncodeToString([]byte(secret))) &&
			!strings.Contains(text, base64.StdEncoding.EncodeToString([]byte(secret)))
	})
}

const packetStream, logStream = "/api/v1/stream/packets", "/api/v1/stream/logs"

// streamRoutes never finish; TestReadOnlyPacketsAreMasked and
// TestLogStreamIsForAdministrators read them.
func streamRoutes() []string { return []string{packetStream, logStream} }

func TestReadOnlyTokenSeesNoCredentials(t *testing.T) {
	server := credentialServer(t)
	handler := server.apiHandler()

	var editorSaw strings.Builder
	for _, policy := range RouteManifest() {
		if !slices.Contains(policy.Methods, http.MethodGet) || slices.Contains(streamRoutes(), policy.Path) {
			continue
		}
		for _, path := range getPaths(t, server, policy.Path) {
			viewerStatus, viewed := readAs(t, handler, viewerToken, path)
			editorStatus, edited := readAs(t, handler, editorToken, path)
			editorSaw.WriteString(edited)
			if editorStatus == http.StatusInternalServerError {
				t.Errorf("GET %s failed, so it was not tested: %s", path, edited)
			}
			if viewerStatus != editorStatus {
				t.Errorf("GET %s = %d for a read-only token, %d for a read-write one", path, viewerStatus, editorStatus)
			}
			if found := exposed(viewed, plantedSecrets()); len(found) > 0 {
				t.Errorf("GET %s shows a read-only token %v", path, found)
			}
		}
	}

	// Without this the test would pass on a server that holds nothing.
	want := slices.Concat(scenarioSecrets(), usmSecrets(), []string{"plantedcomment", "plantedwebhook"})
	if found := exposed(editorSaw.String(), want); len(found) != len(want) {
		t.Errorf("a read-write token saw only %v of %v, so the rest were not planted", found, want)
	}
}

func TestReadOnlyTokenIsToldWhereAlertsGo(t *testing.T) {
	_, body := readAs(t, credentialServer(t).apiHandler(), viewerToken, "/api/v1/alerts")
	if !containsAll(body, `"webhookSet":true`, `"webhookHost":"hooks.example.com"`, `"revision":""`) {
		t.Errorf("alerts = %s", body)
	}
	if strings.Contains(body, "Etag") {
		t.Errorf("a read-only token got a digest of the policy: %s", body)
	}
}

func TestReadOnlyScenarioStillLoads(t *testing.T) {
	_, body := readAs(t, credentialServer(t).apiHandler(), viewerToken, "/api/v1/config")
	if !containsAll(body, plantedDevice, "[REDACTED]", "auth_protocol: sha", "username: ops", "planted.walk") {
		t.Errorf("config = %s", body)
	}
}

func TestReadOnlyPacketsAreMasked(t *testing.T) {
	server := credentialServer(t)
	go server.sseHub.Run()
	t.Cleanup(server.sseHub.Stop)
	web := httptest.NewServer(server.apiHandler())
	t.Cleanup(web.Close)

	streams := map[string]*streamText{viewerToken: {}, editorToken: {}}
	for token, out := range streams {
		follow(t, web, token, packetStream, out)
	}
	waitFor(t, func() bool { return server.sseHub.TotalClientCount() == len(streams) })

	observer := sse.NewPacketObserver(server.sseHub)
	for _, frame := range plantedFrames(t) {
		observer.OnPacket("rx", plantedPacket(frame))
		server.BroadcastCapturePacket(
			gopacket.NewPacket(frame, layers.LinkTypeEthernet, gopacket.Default), layers.LinkTypeEthernet)
	}
	// The greeting and every packet.
	want := 1 + 2*len(plantedFrames(t))
	waitFor(t, func() bool {
		return streams[viewerToken].events() >= want && streams[editorToken].events() >= want
	})

	if found := exposed(streams[viewerToken].String(), plantedSecrets()); len(found) > 0 {
		t.Errorf("the packet stream sends a read-only token %v", found)
	}
	if len(exposed(streams[editorToken].String(), plantedSecrets())) == 0 {
		t.Error("the packet stream sent a read-write token no credential, so none was there to mask")
	}
}

func TestLogStreamIsForAdministrators(t *testing.T) {
	server := credentialServer(t)
	go server.sseHub.Run()
	t.Cleanup(server.sseHub.Stop)

	handler := server.apiHandler()
	for _, token := range []string{viewerToken, editorToken} {
		if status, body := readAs(t, handler, token, logStream); status != http.StatusForbidden ||
			!strings.Contains(body, "admin-scoped token") {
			t.Errorf("log stream for %s = %d %s, want 403 naming the token it needs", token, status, body)
		}
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, logStream, nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("log stream without a token = %d %s, want 401", rec.Code, rec.Body)
	}

	const adminToken = "log-admin"
	server.SetTokens([]tokenstore.ScopedToken{{Value: adminToken, Scope: tokenstore.ScopeAdmin}})
	web := httptest.NewServer(server.apiHandler())
	t.Cleanup(web.Close)
	var log streamText
	follow(t, web, adminToken, logStream, &log)
	waitFor(t, func() bool { return server.sseHub.TotalClientCount() == 1 })
	server.sseHub.BroadcastLog("info", "a line of the service log")
	waitFor(t, func() bool { return strings.Contains(log.String(), "a line of the service log") })
}

// follow copies a stream into out until the test ends.
func follow(t *testing.T, web *httptest.Server, token, path string, out io.Writer) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, web.URL+path, nil)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := web.Client().Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer resp.Body.Close()
		_, _ = io.Copy(out, resp.Body)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

// streamText collects a stream while the test looks at it.
type streamText struct {
	mu   sync.Mutex
	text strings.Builder
}

func (s *streamText) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.text.Write(p)
}

func (s *streamText) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.text.String()
}

func (s *streamText) events() int { return strings.Count(s.String(), "\ndata: ") }

func TestHiddenScenarioFollowsItsSource(t *testing.T) {
	var texts hiddenTexts
	named := func(name string) string {
		return "devices:\n  - name: " + name + "\n    snmp_agent:\n      community: planted\n"
	}
	for _, name := range []string{"before", "before", "after"} {
		got := texts.get("network lab", named(name))
		if !strings.Contains(got, name) || strings.Contains(got, "planted") {
			t.Errorf("scenario %s = %q", name, got)
		}
	}
	if len(texts.bySource) != 1 {
		t.Errorf("%d versions of one scenario are held, want 1", len(texts.bySource))
	}
	for i := range 3 * maxHiddenTexts {
		texts.get(fmt.Sprintf("network %d", i), named("lab"))
	}
	if len(texts.bySource) != maxHiddenTexts {
		t.Errorf("%d scenarios are held, want %d", len(texts.bySource), maxHiddenTexts)
	}
}

// A capture filter runs over the masked frames, so what it matches says nothing
// about the bytes a read-only token is not shown.
func TestReadOnlyCaptureFilterCannotProbe(t *testing.T) {
	capturetest.NeedLibrary(t)
	server := credentialServer(t)
	handler := server.apiHandler()
	// The first letters of plantedcommunity in the first frame, and its checksum.
	frame := plantedFrames(t)[0]
	at := bytes.Index(frame, []byte("plantedcommunity"))
	const udpChecksum, tcpChecksum = 40, 50
	ftp := plantedFrames(t)[2]
	count := func(token, filter string) string {
		req := httptest.NewRequest(http.MethodGet,
			"/api/v1/sessions/default/capture/export?filter="+url.QueryEscape(filter), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("export with %q = %d: %s", filter, rec.Code, rec.Body)
		}
		return rec.Header().Get("X-Niac-Frame-Count")
	}
	for name, filter := range map[string]string{
		"the community":    fmt.Sprintf("ether[%d:4] = 0x%x", at, frame[at:at+4]),
		"the UDP checksum": fmt.Sprintf("udp and ether[%d:2] = 0x%x", udpChecksum, frame[udpChecksum:udpChecksum+2]),
		"the TCP checksum": fmt.Sprintf("tcp and ether[%d:2] = 0x%x", tcpChecksum, ftp[tcpChecksum:tcpChecksum+2]),
	} {
		if got := count(editorToken, filter); got == "0" {
			t.Errorf("%s: a read-write token matched nothing, so the filter is wrong", name)
		}
		if got := count(viewerToken, filter); got != "0" {
			t.Errorf("%s: a read-only token learned that %s frames match", name, got)
		}
	}
	if got := count(viewerToken, "udp port 161"); got != "3" {
		t.Errorf("a filter on what is shown matched %s frames, want 3", got)
	}
}

// Fields that hold a credential are masked by their place in the protocol, and
// a value that was replaced is masked for as long as the daemon runs.
func TestMaskKnowsShortAndReplacedCredentials(t *testing.T) {
	server := credentialServer(t)
	mask := server.streamMask()
	tcp := func(port layers.TCPPort) *layers.TCP {
		return &layers.TCP{SrcPort: 40002, DstPort: port, PSH: true, ACK: true}
	}
	for name, frame := range map[string][]byte{
		"short FTP password": plantedFrame(t, tcp(21), []byte("PASS qz\r\n")),
		"short community":    plantedFrame(t, &layers.UDP{SrcPort: 40000, DstPort: 161}, snmpGet(t, "qz")),
		"basic auth":         plantedFrame(t, tcp(80), []byte("GET / HTTP/1.1\r\nAuthorization: Basic qzqz\r\n\r\n")),
	} {
		if !bytes.Contains(frame, []byte("qz")) {
			t.Fatalf("%s: nothing planted", name)
		}
		got := mask.Frame(frame, layers.LinkTypeEthernet)
		if bytes.Contains(got, []byte("qz")) || len(got) != len(frame) {
			t.Errorf("%s is shown: %q", name, got)
		}
	}

	server.updateAlertConfig(AlertConfig{PacketsThreshold: 5, WebhookURL: "https://other.example.com/new"})
	server.ClearSimulation()
	if !slices.Contains(server.CredentialsInUse(), plantedWebhook) {
		t.Error("the replaced webhook address is no longer scrubbed from the support bundle")
	}
	if got := mask.Frame(plantedFrames(t)[2], layers.LinkTypeEthernet); bytes.Contains(got, []byte("planted")) {
		t.Errorf("a replaced credential is shown: %q", got)
	}
}

// The engine ID is public, so it stays: a masked message still says whose it is.
func TestMaskKeepsTheEngineID(t *testing.T) {
	frame := plantedFrame(t, &layers.UDP{SrcPort: 40000, DstPort: 162}, snmpV3("engine-1"))
	got := credentialServer(t).streamMask().Frame(frame, layers.LinkTypeEthernet)
	if !bytes.Contains(got, []byte("engine-1")) || len(got) != len(frame) {
		t.Errorf("masked frame = %q", got)
	}
}

func TestRetainIsBounded(t *testing.T) {
	var known atomic.Pointer[[]string]
	for i := range maxRetainedSecrets + 10 {
		retain(&known, []string{strconv.Itoa(i), "current"})
	}
	got := *known.Load()
	if len(got) != maxRetainedSecrets+2 || got[len(got)-1] != "current" || slices.Contains(got, "0") {
		t.Errorf("%d credentials are held, ending in %q", len(got), got[len(got)-1])
	}
}

func waitFor(t *testing.T, ready func() bool) {
	t.Helper()
	for range 3000 {
		if ready() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out")
}

// saveAttempt sends back, as an edit, something a read-only token was shown.
type saveAttempt struct {
	name, method, path string
	body               any
}

func saveAttempts(t *testing.T, handler http.Handler) []saveAttempt {
	t.Helper()
	read := func(path string, into any) {
		_, answer := readAs(t, handler, viewerToken, path)
		_, body, _ := strings.Cut(answer, "\n")
		if err := json.Unmarshal([]byte(body), into); err != nil {
			t.Fatalf("GET %s: %v: %s", path, err, body)
		}
	}
	var scenario struct {
		Content string `json:"content"`
	}
	read("/api/v1/config", &scenario)
	devicePath := "/api/v1/config/devices/" + plantedDevice
	var device DeviceResponse
	read(devicePath, &device)
	named := func(name string) map[string]string {
		return map[string]string{"name": name, "content": scenario.Content}
	}

	return []saveAttempt{
		{"configuration", http.MethodPut, "/api/v1/config", scenario},
		{"network", http.MethodPost, "/api/v1/library/networks", named("planted")},
		{"new draft", http.MethodPost, "/api/v1/library/drafts", named("copy")},
		{"draft", http.MethodPut, "/api/v1/library/drafts/planted", scenario},
		{"device YAML", http.MethodPut, devicePath, map[string]string{"rawYaml": device.RawYAML}},
		{"properties only", http.MethodPut, "/api/v1/library/drafts/planted", map[string]string{
			"content": "devices:\n  - name: sw\n    type: switch\n    mac: \"02:00:00:00:00:03\"\n" +
				"    ips: [\"10.97.0.2\"]\n    properties: {api_token: \"[REDACTED]\"}\n",
		}},
		{"device fields", http.MethodPut, devicePath, map[string]any{
			"snmpAgent": map[string]string{"community": device.SNMPAgent.Community},
		}},
	}
}

// savedScenarios is every scenario the server has on disk.
func savedScenarios(t *testing.T, server *Server) string {
	t.Helper()
	network, err := server.library.ReadNetwork("planted")
	if err != nil {
		t.Fatal(err)
	}
	draft, err := server.library.ReadDraft("planted")
	if err != nil {
		t.Fatal(err)
	}
	running, err := os.ReadFile(server.configPath())
	if err != nil {
		t.Fatal(err)
	}

	return network.Content + draft.Content + string(running)
}

// A copy read without its credentials must not replace the real ones.
func TestScenarioWithoutCredentialsIsNotSaved(t *testing.T) {
	server := credentialServer(t)
	handler := server.apiHandler()
	before := savedScenarios(t, server)
	draft, err := server.library.ReadDraft("planted")
	if err != nil {
		t.Fatal(err)
	}

	for _, save := range saveAttempts(t, handler) {
		t.Run(save.name, func(t *testing.T) {
			body, marshalErr := json.Marshal(save.body)
			if marshalErr != nil {
				t.Fatal(marshalErr)
			}
			req := httptest.NewRequest(save.method, save.path, bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+adminToken)
			req.Header.Set("X-Csrf-Token", testCSRFToken(t, server, adminToken))
			req.Header.Set("If-Match", anyRevision)
			if strings.HasSuffix(save.path, "/drafts/planted") {
				req.Header.Set("If-Match", quoteETag(draft.Revision))
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest ||
				!strings.Contains(rec.Body.String(), config.ErrCredentialsRemoved.Error()) {
				t.Errorf("save = %d %s", rec.Code, rec.Body)
			}
			if savedScenarios(t, server) != before {
				t.Error("the save changed what is on disk")
			}
		})
	}
	if _, err = server.library.ReadDraft("copy"); err == nil {
		t.Error("a draft without credentials was saved")
	}
}

// A failed delivery must not put the webhook's address in the log.
func TestWebhookFailureLogsOnlyTheHost(t *testing.T) {
	var logs bytes.Buffer
	server := &Server{logger: slog.New(slog.NewTextHandler(&logs, nil))}
	for _, address := range []string{
		"https://user:plantedpass@hooks.invalid/services/plantedpath?key=plantedquery",
		"https://hooks.invalid:plantedport/services/plantedpath",
		"https://hooks.invalid/services/plantedpath/%zz",
	} {
		server.postAlertWebhook(address, []byte("{}"))
	}
	if got := logs.String(); strings.Contains(got, "planted") || strings.Count(got, "\n") != 3 {
		t.Errorf("log = %s", got)
	}
	if !strings.Contains(logs.String(), "host=hooks.invalid") {
		t.Errorf("the log does not say which host failed: %s", logs.String())
	}
}

// asEditor gives a request made straight to a handler the scope the auth
// middleware would have put on it for a read-write token.
func asEditor(req *http.Request) *http.Request {
	return req.WithContext(auth.WithScope(req.Context(), tokenstore.ScopeReadWrite))
}
