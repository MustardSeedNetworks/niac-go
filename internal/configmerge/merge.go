// Package configmerge layers one scenario over another. `niac config merge`
// and the Compare & Merge page's server merge both call it.
package configmerge

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

// Replacement names one base entry whose content the overlay replaced.
type Replacement struct {
	// Section is the entry's place in the document: "devices", "networks" or
	// "segments[20].devices".
	Section string `json:"section"`
	// Name is empty for the capture playback, which has none.
	Name string `json:"name"`
}

func (r Replacement) String() string { return strings.TrimSpace(r.Section + " " + r.Name) }

// Result is a merged scenario.
type Result struct {
	Config *config.Config
	YAML   []byte
	// Replaced lists, in document order, the base entries whose content the
	// overlay replaced. An entry both documents state identically is not here.
	Replaced []Replacement
}

// ConflictError reports two scenarios that each load but do not combine into
// one that does, with each reason. Nothing is merged: picking a side would drop the
// other's data.
type ConflictError struct {
	Conflicts []apierr.Detail
}

func (e *ConflictError) Error() string {
	lines := make([]string, len(e.Conflicts))
	for i, conflict := range e.Conflicts {
		lines[i] = conflict.Reason
		if conflict.Field != "" {
			lines[i] = conflict.Field + ": " + conflict.Reason
		}
	}

	return "the two configurations conflict:\n  - " + strings.Join(lines, "\n  - ")
}

// Merge layers overlay over base.
//
// Every named entry (device, network, attachment, behavior timeline) of either
// document is in the result. The overlay's entry replaces the base entry of
// the same name whole, and its other entries follow the base's in their own
// order. Segments pair up by tag and merge their devices the same way; a
// document with plain devices counts as one untagged segment once the other
// has segments. Discovery defaults merge per protocol, and the overlay's
// capture playback replaces the base's.
//
// outputDir is the directory the result will be written to, for documents
// loaded by absolute path; it is empty for documents that have no location.
// roots confine the files the result names, as in config.LoadYAMLBytesManaged:
// an include path from one document and a walk from the other can lead where
// neither does alone.
func Merge(base, overlay *config.Config, outputDir string, roots []string) (*Result, error) {
	merged, replaced, err := layer(base, overlay)
	if err != nil {
		return nil, err
	}

	merged.ApplyDiscoveryDefaults()

	data, err := marshal(merged, outputDir)
	if err != nil {
		return nil, fmt.Errorf("serialize merged configuration: %w", err)
	}
	// The limits that hold for one document (one playback, 64 timelines,
	// phases that do not overlap) are the loader's to judge.
	if _, err = config.LoadYAMLBytesManaged(data, outputDir, roots); err != nil {
		if invalid, ok := errors.AsType[*converter.InvalidError](err); ok {
			return nil, &ConflictError{Conflicts: invalid.Findings}
		}
		return nil, &ConflictError{Conflicts: []apierr.Detail{{Reason: err.Error()}}}
	}
	if conflicts := introducedFindings(base, overlay, merged); len(conflicts) > 0 {
		return nil, &ConflictError{Conflicts: conflicts}
	}

	return &Result{Config: merged, YAML: data, Replaced: replaced}, nil
}

func marshal(cfg *config.Config, dir string) ([]byte, error) {
	if dir == "" {
		return config.MarshalConfigYAML(cfg)
	}

	return config.MarshalConfigYAMLIn(cfg, dir)
}

// introducedFindings are the validation errors of the merged scenario that
// neither input has by itself, such as two devices claiming one address. An
// error an input came with is not the merge's to refuse.
func introducedFindings(base, overlay, merged *config.Config) []apierr.Detail {
	known := make(map[string]bool)
	for _, input := range []*config.Config{base, overlay} {
		for _, finding := range fabric.Validate(input, "").Errors {
			known[finding.Message] = true
		}
	}

	var conflicts []apierr.Detail
	for _, finding := range fabric.Validate(merged, "").Errors {
		if !known[finding.Message] {
			conflicts = append(conflicts, apierr.Detail{
				Field: finding.Field, Reason: finding.Message, Text: finding.Text,
			})
		}
	}

	return conflicts
}

// merger collects the replacements made while two documents are layered.
type merger struct {
	replaced []Replacement
}

// layer combines the documents without judging the result. Every field of
// config.Config is handled here; TestEveryFieldSurvivesMerge fails when one is
// added to the model and not to this function.
func layer(base, overlay *config.Config) (*config.Config, []Replacement, error) {
	includePath, err := mergeIncludePath(base, overlay)
	if err != nil {
		return nil, nil, err
	}

	var m merger
	merged := &config.Config{
		IncludePath:        includePath,
		CapturePlayback:    pick(&m, "capture_playbacks", "", base.CapturePlayback, overlay.CapturePlayback),
		DiscoveryProtocols: m.discovery(base.DiscoveryProtocols, overlay.DiscoveryProtocols),
		Networks: named(&m, "networks", base.Networks, overlay.Networks,
			func(n config.Network) string { return n.Name }),
		Attachments: named(&m, "attachments", base.Attachments, overlay.Attachments,
			func(a config.LogicalAttachment) string { return a.Name }),
		BehaviorTimelines: named(&m, "behavior_timelines", base.BehaviorTimelines, overlay.BehaviorTimelines,
			func(t config.BehaviorTimeline) string { return t.Name }),
	}
	if len(base.Segments) == 0 && len(overlay.Segments) == 0 {
		merged.Devices = m.devices("devices", base.Devices, overlay.Devices)
	} else {
		merged.Segments = m.segments(segmentsOf(base), segmentsOf(overlay))
	}

	return merged, m.replaced, nil
}

// named layers overlay's entries over base's. A base entry gives way to the
// first overlay entry of its name; everything else is kept in order.
func named[T any](m *merger, section string, base, overlay []T, name func(T) string) []T {
	replacements := make(map[string]int, len(overlay))
	for i, entry := range overlay {
		key := name(entry)
		if _, seen := replacements[key]; key != "" && !seen {
			replacements[key] = i
		}
	}

	merged := make([]T, 0, len(base)+len(overlay))
	used := make([]bool, len(overlay))
	for _, entry := range base {
		i, found := replacements[name(entry)]
		if !found || used[i] {
			merged = append(merged, entry)
			continue
		}
		used[i] = true
		merged = append(merged, overlay[i])
		m.record(section, name(entry), entry, overlay[i])
	}
	for i, entry := range overlay {
		if !used[i] {
			merged = append(merged, entry)
		}
	}

	return merged
}

// pick returns the overlay's value where it states one.
func pick[T any](m *merger, section, name string, base, overlay *T) *T {
	if overlay == nil {
		return base
	}
	if base != nil {
		m.record(section, name, base, overlay)
	}

	return overlay
}

func (m *merger) record(section, name string, base, overlay any) {
	if !reflect.DeepEqual(base, overlay) {
		m.replaced = append(m.replaced, Replacement{Section: section, Name: name})
	}
}

func (m *merger) devices(section string, base, overlay []config.Device) []config.Device {
	return named(m, section, base, overlay, func(d config.Device) string { return d.Name })
}

func (m *merger) discovery(base, overlay *config.DiscoveryProtocols) *config.DiscoveryProtocols {
	if base == nil || overlay == nil {
		return pick(m, "discovery_protocols", "", base, overlay)
	}
	const section = "discovery_protocols"

	return &config.DiscoveryProtocols{
		LLDP: pick(m, section, "lldp", base.LLDP, overlay.LLDP),
		CDP:  pick(m, section, "cdp", base.CDP, overlay.CDP),
		EDP:  pick(m, section, "edp", base.EDP, overlay.EDP),
		FDP:  pick(m, section, "fdp", base.FDP, overlay.FDP),
	}
}

func segmentsOf(cfg *config.Config) []config.Segment {
	if cfg.DeviceCount() == 0 {
		return nil
	}

	return cfg.NormalizedSegments()
}

func (m *merger) segments(base, overlay []config.Segment) []config.Segment {
	overlayByTag := make(map[int]config.Segment, len(overlay))
	for _, segment := range overlay {
		overlayByTag[segment.Tag] = segment
	}

	merged := make([]config.Segment, 0, len(base)+len(overlay))
	for _, segment := range base {
		if over, found := overlayByTag[segment.Tag]; found {
			section := "segments[" + segmentTag(segment.Tag) + "].devices"
			segment.Devices = m.devices(section, segment.Devices, over.Devices)
			delete(overlayByTag, segment.Tag)
		}
		merged = append(merged, segment)
	}
	for _, segment := range overlay {
		if _, left := overlayByTag[segment.Tag]; left {
			merged = append(merged, segment)
		}
	}

	return merged
}

func segmentTag(tag int) string {
	if tag == config.UntaggedTag {
		return "untagged"
	}

	return strconv.Itoa(tag)
}

// mergeIncludePath finds the one directory both documents' walk files can be
// named under. The loader has already resolved each walk against its own
// document's include path, so a shared parent changes no file.
func mergeIncludePath(base, overlay *config.Config) (string, error) {
	first, second := base.IncludePath, overlay.IncludePath
	if first == second {
		return first, nil
	}

	baseWalks, overlayWalks := readsWalks(base), readsWalks(overlay)
	switch {
	case baseWalks && !overlayWalks:
		return first, nil
	case overlayWalks && !baseWalks:
		return second, nil
	case !baseWalks && first == "":
		return second, nil
	case !baseWalks && second == "":
		return first, nil
	case first == "" || second == "":
		return "", nil
	}

	if parent, found := commonParent(first, second); found {
		return parent, nil
	}

	return "", &ConflictError{Conflicts: []apierr.Detail{
		i18n.FoundIncludePathsApart.At("include_path", apierr.Values{"first": first, "second": second}),
	}}
}

func commonParent(first, second string) (string, bool) {
	for dir := filepath.Clean(first); ; dir = filepath.Dir(dir) {
		// The loader takes no walk below a bare root.
		if dir == filepath.Dir(dir) && dir != "." {
			return "", false
		}
		if rel, err := filepath.Rel(dir, second); err == nil && filepath.IsLocal(rel) {
			if dir == "." {
				return "", true
			}

			return dir, true
		}
		if dir == "." {
			return "", false
		}
	}
}

func readsWalks(cfg *config.Config) bool {
	for _, segment := range cfg.NormalizedSegments() {
		for i := range segment.Devices {
			snmp := &segment.Devices[i].SNMPConfig
			if snmp.WalkFile != "" || len(snmp.WalkFiles) > 0 || len(snmp.CommunityIncludes) > 0 {
				return true
			}
		}
	}

	return false
}
