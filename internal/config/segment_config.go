package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

// ErrSegmentConfigSections means a segment's `config:` file declares something
// the scenario using it cannot carry.
var ErrSegmentConfigSections = errors.New("segment configuration cannot be used here")

// maxBehaviorTimelines is the limit converter.Config sets on one document, held
// again once the segment files' timelines have joined the scenario's own.
const maxBehaviorTimelines = 64

// adoptSegmentConfig takes over what a segment's configuration file declares
// besides its devices. As in internal/configmerge, a named entry joins the
// scenario's own and discovery defaults combine per protocol. Neither side is
// an overlay here, so two different statements of one thing are refused, not
// replaced. TestSegmentConfigDropsNothing fails when a field is added to
// Config and not handled here.
//
// The loader has already resolved the file's walks against its own include
// path, so the include path itself has nothing left to say.
func (c *Config) adoptSegmentConfig(loaded *Config, path string) error {
	adopter := segmentAdopter{}
	if len(loaded.Segments) > 0 {
		adopter.refusef("segments: a segment's file cannot have segments of its own")
	}
	// The routed fabric is compiled from a scenario's top-level devices, so a
	// segment's devices would be left without the networks they name.
	if len(loaded.Networks) > 0 {
		adopter.refusef("networks: segments are not routed; run this scenario as a session of its own")
	}
	if len(loaded.Attachments) > 0 {
		adopter.refusef("attachments: segments are not routed; run this scenario as a session of its own")
	}

	timelines := adopter.timelines(c.BehaviorTimelines, loaded.BehaviorTimelines)
	discovery := adopter.discovery(c.DiscoveryProtocols, loaded.DiscoveryProtocols)
	playback, err := locatedPlayback(loaded.CapturePlayback, filepath.Dir(path))
	if err != nil {
		return err
	}
	playback = adoptOne(&adopter, "capture_playbacks", c.CapturePlayback, playback)

	if len(adopter.refusals) > 0 {
		return fmt.Errorf("%w:\n  - %s", ErrSegmentConfigSections, strings.Join(adopter.refusals, "\n  - "))
	}
	c.BehaviorTimelines, c.DiscoveryProtocols, c.CapturePlayback = timelines, discovery, playback

	return nil
}

// segmentAdopter collects why a segment's file cannot join the scenario.
type segmentAdopter struct {
	refusals []string
}

func (a *segmentAdopter) refusef(format string, args ...any) {
	a.refusals = append(a.refusals, fmt.Sprintf(format, args...))
}

func (a *segmentAdopter) timelines(own, loaded []BehaviorTimeline) []BehaviorTimeline {
	adopted := slices.Clone(own)
	for _, timeline := range loaded {
		same := slices.IndexFunc(own, func(existing BehaviorTimeline) bool { return existing.Name == timeline.Name })
		switch {
		case same < 0:
			adopted = append(adopted, timeline)
		case !reflect.DeepEqual(own[same], timeline):
			a.refusef("behavior_timelines: the scenario already has a different timeline named %q", timeline.Name)
		}
	}
	if len(adopted) > maxBehaviorTimelines {
		a.refusef("behavior_timelines: the scenario would have %d, and the limit is %d",
			len(adopted), maxBehaviorTimelines)
	}

	return adopted
}

func (a *segmentAdopter) discovery(own, loaded *DiscoveryProtocols) *DiscoveryProtocols {
	if own == nil || loaded == nil {
		return adoptOne(a, "discovery_protocols", own, loaded)
	}

	return &DiscoveryProtocols{
		LLDP: adoptOne(a, "discovery_protocols.lldp", own.LLDP, loaded.LLDP),
		CDP:  adoptOne(a, "discovery_protocols.cdp", own.CDP, loaded.CDP),
		EDP:  adoptOne(a, "discovery_protocols.edp", own.EDP, loaded.EDP),
		FDP:  adoptOne(a, "discovery_protocols.fdp", own.FDP, loaded.FDP),
	}
}

// adoptOne returns the one statement of a value that a scenario holds once.
func adoptOne[T any](a *segmentAdopter, section string, own, loaded *T) *T {
	if own == nil {
		return loaded
	}
	if loaded != nil && !reflect.DeepEqual(own, loaded) {
		a.refusef("%s: the scenario already states this differently, and it holds one", section)
	}

	return own
}

// locatedPlayback names the capture by absolute path: a relative one is
// resolved against the document that states it, which stops being this file.
func locatedPlayback(playback *CapturePlayback, dir string) (*CapturePlayback, error) {
	if playback == nil || filepath.IsAbs(playback.FileName) {
		return playback, nil
	}
	absolute, err := filepath.Abs(filepath.Join(dir, playback.FileName))
	if err != nil {
		return nil, fmt.Errorf("resolve capture %s: %w", playback.FileName, err)
	}
	located := *playback
	located.FileName = absolute

	return &located, nil
}
