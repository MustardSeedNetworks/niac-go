// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"net/http"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/MustardSeedNetworks/roots/pkg/redact"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"
	"github.com/MustardSeedNetworks/niac-go/internal/api/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/api/sse"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/packetdecode"
	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

// A read-only token sees every page a read-write one does, without the
// credentials on it: scenarios, packets, log lines and the alert webhook reach
// it with those removed. TestReadOnlyTokenSeesNoCredentials reads every GET
// route to hold a new one to that.

// hidesCredentials reports whether the answer to r must leave credentials out.
// A request with no scope never went through the auth middleware, so it is
// treated as the least trusted.
func hidesCredentials(r *http.Request) bool {
	scope, ok := auth.ScopeFromContext(r.Context())

	return !ok || scope < tokenstore.ScopeReadWrite
}

// readableConfig is cfg as r may see it.
func (s *Server) readableConfig(r *http.Request, cfg *config.Config) *config.Config {
	if !hidesCredentials(r) {
		return cfg
	}
	if running := s.hiddenConfigs.Load(); running != nil {
		if hidden, ok := (*running)[cfg]; ok {
			return hidden
		}
	}

	return cfg.WithoutCredentials()
}

// unreadableScenario stands in for scenario text whose credentials cannot be
// found because it does not read as a scenario.
const unreadableScenario = "# This does not read as a scenario, so its text is shown only to a token that can edit it.\n"

// readableScenario is the text of the scenario saved at source as r may see it.
func (s *Server) readableScenario(r *http.Request, source, content string) string {
	if !hidesCredentials(r) {
		return content
	}

	return s.hiddenTexts.get(source, content)
}

// maxHiddenTexts bounds the scenarios hiddenTexts holds: a pack is megabytes.
const maxHiddenTexts = 8

// hiddenTexts keeps scenarios without their credentials, one version of each,
// so a page that is read again and again hides them once. The zero value is
// ready to use.
type hiddenTexts struct {
	mu       sync.Mutex
	bySource map[string]hiddenText
}

type hiddenText struct {
	revision string
	text     string
}

// get returns content without its credentials. A source whose content changed
// loses its earlier version. Readers of a scenario being hidden wait for it
// rather than each doing the same work.
func (h *hiddenTexts) get(source, content string) string {
	revision := revisionOf([]byte(content))
	h.mu.Lock()
	defer h.mu.Unlock()
	if held, ok := h.bySource[source]; ok && held.revision == revision {
		return held.text
	}

	text, err := config.TextWithoutCredentials(content)
	if err != nil {
		text = unreadableScenario
	}
	if h.bySource == nil {
		h.bySource = make(map[string]hiddenText)
	}
	delete(h.bySource, source)
	for other := range h.bySource {
		if len(h.bySource) < maxHiddenTexts {
			break
		}
		delete(h.bySource, other)
	}
	h.bySource[source] = hiddenText{revision: revision, text: text}

	return text
}

// publishSecrets prepares what a read-only token is shown of the
// configurations in use: their credentials for secrets, and a copy without them
// for readableConfig. The caller holds configMu, or is the only user of s.
func (s *Server) publishSecrets() {
	running := []*config.Config{s.cfg.Config}
	for _, state := range s.simulations {
		running = append(running, state.config)
	}
	var found []string
	hidden := make(map[*config.Config]*config.Config, len(running))
	for _, cfg := range running {
		if _, done := hidden[cfg]; done {
			continue
		}
		hidden[cfg] = cfg.WithoutCredentials()
		found = append(found, cfg.Credentials()...)
	}
	s.hiddenConfigs.Store(&hidden)
	retain(&s.configSecrets, found)
}

// maxRetainedSecrets bounds the replaced credentials retain keeps: each is
// searched for in every packet a read-only client is sent.
const maxRetainedSecrets = 256

// retain adds found to the credentials kept in known. One that is replaced
// stays: captured frames and log lines from before the change still carry it,
// and they last until the daemon stops. The oldest go when there are too many.
func retain(known *atomic.Pointer[[]string], found []string) {
	var replaced []string
	if held := known.Load(); held != nil {
		replaced = slices.DeleteFunc(slices.Clone(*held), func(old string) bool { return slices.Contains(found, old) })
		replaced = replaced[max(0, len(replaced)-maxRetainedSecrets):]
	}
	all := slices.Concat(replaced, found)
	known.Store(&all)
}

// publishWebhookSecrets records the credential in the alert webhook for
// secrets. The caller holds alertMu.
func (s *Server) publishWebhookSecrets() {
	retain(&s.webhookSecrets, support.WebhookSecrets(s.alert.WebhookURL))
}

// secrets lists the credentials in use since the daemon started, to mask in
// packets and log lines. It
// takes no lock: a log line can be written while any of them is held.
func (s *Server) secrets() []string {
	var all []string
	if found := s.configSecrets.Load(); found != nil {
		all = append(all, *found...)
	}
	if found := s.webhookSecrets.Load(); found != nil {
		all = append(all, *found...)
	}

	return all
}

// CredentialsInUse is secrets for the support bundle, which scrubs them from
// the log.
func (s *Server) CredentialsInUse() []string { return s.secrets() }

func (s *Server) streamMask() sse.Mask {
	return sse.Mask{
		Text: func(message string) string { return redact.Values(message, s.secrets()) },
		Frame: func(frame []byte, link layers.LinkType) []byte {
			return packetdecode.MaskFrame(frame, link, s.secrets())
		},
	}
}

// readableAnalysis is an uploaded capture's analysis as r may see it.
func (s *Server) readableAnalysis(r *http.Request, result *capture.AnalysisResult) *capture.AnalysisResult {
	if !hidesCredentials(r) {
		return result
	}
	masked := *result
	masked.Packets = make([]capture.Packet, len(result.Packets))
	secrets := s.secrets()
	for i := range result.Packets {
		masked.Packets[i] = result.Packets[i].Masked(secrets)
	}

	return &masked
}
