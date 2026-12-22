package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// state sets value to something other than its zero.
func state(t *testing.T, value reflect.Value) {
	t.Helper()
	if value.Kind() == reflect.Pointer {
		value.Set(reflect.New(value.Type().Elem()))
		return
	}
	if value.Kind() == reflect.Slice {
		value.Set(reflect.MakeSlice(value.Type(), 1, 1))
		return
	}
	if value.Kind() != reflect.String {
		t.Fatalf("state cannot set a %s; teach it the new kind", value.Type())
	}
	value.SetString("x")
}

// TestSegmentConfigDropsNothing states each field of the model in a segment's
// file. The scenario carries it or the load refuses the file; a field added to
// Config fails here until adoptSegmentConfig handles it.
func TestSegmentConfigDropsNothing(t *testing.T) {
	carriedByTheSegment := map[string]bool{
		"Devices":     true, // the segment's own device set
		"IncludePath": true, // already applied to every walk in Devices
	}
	for field := range reflect.TypeFor[Config]().Fields() {
		if carriedByTheSegment[field.Name] {
			continue
		}
		loaded, scenario := &Config{}, &Config{}
		state(t, reflect.ValueOf(loaded).Elem().FieldByIndex(field.Index))
		err := scenario.adoptSegmentConfig(loaded, "/demos/site.yaml")
		if err != nil {
			if !errors.Is(err, ErrSegmentConfigSections) {
				t.Errorf("%s: %v", field.Name, err)
			}
			continue
		}
		if reflect.ValueOf(scenario).Elem().FieldByIndex(field.Index).IsZero() {
			t.Errorf("%s is dropped without a message", field.Name)
		}
	}
	for field := range reflect.TypeFor[DiscoveryProtocols]().Fields() {
		loaded := &Config{DiscoveryProtocols: &DiscoveryProtocols{}}
		state(t, reflect.ValueOf(loaded.DiscoveryProtocols).Elem().FieldByIndex(field.Index))
		scenario := &Config{DiscoveryProtocols: &DiscoveryProtocols{}}
		if err := scenario.adoptSegmentConfig(loaded, "/demos/site.yaml"); err != nil {
			t.Fatal(err)
		}
		if reflect.ValueOf(scenario.DiscoveryProtocols).Elem().FieldByIndex(field.Index).IsZero() {
			t.Errorf("DiscoveryProtocols.%s is dropped without a message", field.Name)
		}
	}
}

const segmentDemo = `
discovery_protocols: {lldp: {enabled: true, interval: 15}}
capture_playbacks: [{file_name: demo.pcap, loop_time: 500}]
behavior_timelines:
  - name: demo-flap
    repeat_count: 1
    phases:
      - {name: down, start_offset_ms: 0, duration_ms: 1000,
         faults: [{device: demo-sw, interface: g1, type: link_down, value: 1}]}
devices:
  - name: demo-sw
    type: switch
    mac: "02:00:00:00:02:01"
    ips: ["10.0.0.1"]
    interfaces: [{name: g1, speed: 1000}]
`

// loadWithSegment loads a scenario whose tag-20 segment is a file holding demo.
func loadWithSegment(t *testing.T, scenario, demo string) (*Config, string, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "demos"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "demos", "site.yaml"), demo)
	parent := filepath.Join(dir, "scenario.yaml")
	writeFile(t, parent, scenario+"\nsegments:\n  - {tag: 20, config: demos/site.yaml}\n")
	cfg, err := LoadYAML(parent)

	return cfg, dir, err
}

func TestSegmentConfigSectionsJoinTheScenario(t *testing.T) {
	cfg, dir, err := loadWithSegment(t, "discovery_protocols: {cdp: {enabled: true}}", segmentDemo)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.BehaviorTimelines) != 1 || cfg.BehaviorTimelines[0].Name != "demo-flap" {
		t.Errorf("timelines = %+v, want demo-flap", cfg.BehaviorTimelines)
	}
	if want := filepath.Join(dir, "demos", "demo.pcap"); cfg.CapturePlayback == nil ||
		cfg.CapturePlayback.FileName != want {
		t.Errorf("capture = %+v, want %s", cfg.CapturePlayback, want)
	}
	if cfg.DiscoveryProtocols.LLDP == nil || cfg.DiscoveryProtocols.CDP == nil {
		t.Errorf("discovery = %+v, want the scenario's CDP and the file's LLDP", cfg.DiscoveryProtocols)
	}

	saved, err := MarshalConfigYAMLIn(cfg, dir)
	if err != nil {
		t.Fatal(err)
	}
	again, err := LoadYAMLBytesManaged(saved, dir, nil)
	if err != nil {
		t.Fatalf("the saved scenario does not load: %v\n%s", err, saved)
	}
	if !reflect.DeepEqual(again.BehaviorTimelines, cfg.BehaviorTimelines) {
		t.Errorf("a save changed the timelines:\n%s", saved)
	}
}

func TestSegmentConfigRefusesWhatTheScenarioCannotCarry(t *testing.T) {
	const device = "devices:\n  - {name: r1, type: router, mac: \"02:00:00:00:00:01\", ips: [10.1.0.1]}\n"
	for name, tt := range map[string]struct{ scenario, demo, want string }{
		"networks": {
			demo: "networks: [{name: users, subnet: 10.1.0.0/24}]\n" + device, want: "networks:",
		},
		"attachments": {
			demo: "networks: [{name: users, subnet: 10.1.0.0/24}]\n" +
				"attachments: [{name: tester, connect: users}]\n" + device,
			want: "attachments:",
		},
		"segments": {
			demo: "segments:\n  - tag: 30\n    " + strings.ReplaceAll(device, "\n", "\n    "), want: "segments:",
		},
		"another capture": {
			scenario: "capture_playbacks: [{file_name: own.pcap}]", demo: segmentDemo, want: "capture_playbacks:",
		},
		"another discovery default": {
			scenario: "discovery_protocols: {lldp: {enabled: false}}", demo: segmentDemo, want: "discovery_protocols.lldp:",
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := loadWithSegment(t, tt.scenario, tt.demo)
			if !errors.Is(err, ErrSegmentConfigSections) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want ErrSegmentConfigSections naming %q", err, tt.want)
			}
		})
	}
}

func TestSegmentConfigRefusesADifferentTimelineOfTheSameName(t *testing.T) {
	scenario := &Config{BehaviorTimelines: []BehaviorTimeline{{Name: "flap", RepeatCount: 1}}}
	same := &Config{BehaviorTimelines: []BehaviorTimeline{{Name: "flap", RepeatCount: 1}}}
	if err := scenario.adoptSegmentConfig(same, "/demos/site.yaml"); err != nil {
		t.Errorf("an identical timeline was refused: %v", err)
	}
	if len(scenario.BehaviorTimelines) != 1 {
		t.Errorf("timelines = %d, want the identical one held once", len(scenario.BehaviorTimelines))
	}
	other := &Config{BehaviorTimelines: []BehaviorTimeline{{Name: "flap", RepeatCount: 2}}}
	if err := scenario.adoptSegmentConfig(other, "/demos/site.yaml"); !errors.Is(err, ErrSegmentConfigSections) {
		t.Errorf("error = %v, want ErrSegmentConfigSections", err)
	}
	many := &Config{}
	for i := range maxBehaviorTimelines {
		many.BehaviorTimelines = append(many.BehaviorTimelines, BehaviorTimeline{Name: strings.Repeat("t", i+1)})
	}
	if err := scenario.adoptSegmentConfig(many, "/demos/site.yaml"); !errors.Is(err, ErrSegmentConfigSections) {
		t.Errorf("one timeline over the limit: error = %v, want ErrSegmentConfigSections", err)
	}
}

func TestFaultLimitsApplyInsideSegments(t *testing.T) {
	const demo = "devices:\n  - name: r1\n    type: router\n    mac: \"02:00:00:00:00:01\"\n    ips: [10.1.0.1]\n" +
		"    faults: [{type: cpu_percent, value: 600}]\n"
	if _, _, err := loadWithSegment(t, "", demo); !errors.Is(err, ErrAuthoredFaultValue) {
		t.Errorf("segment file: error = %v, want ErrAuthoredFaultValue", err)
	}
	inline := "segments:\n  - tag: 20\n    " + strings.ReplaceAll(demo, "\n", "\n    ")
	if _, err := LoadYAMLBytes([]byte(inline)); !errors.Is(err, ErrAuthoredFaultValue) {
		t.Errorf("inline segment: error = %v, want ErrAuthoredFaultValue", err)
	}
}
