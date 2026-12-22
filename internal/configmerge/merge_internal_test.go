package configmerge

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

// fill sets every field below value to something other than its zero.
func fill(t *testing.T, value reflect.Value) {
	t.Helper()
	if value.Type() == reflect.TypeFor[netip.Addr]() {
		value.Set(reflect.ValueOf(netip.MustParseAddr("192.0.2.1")))
		return
	}
	kind := value.Kind()
	switch {
	case kind == reflect.Pointer:
		value.Set(reflect.New(value.Type().Elem()))
		fill(t, value.Elem())
	case kind == reflect.Slice:
		value.Set(reflect.MakeSlice(value.Type(), 1, 1))
		fill(t, value.Index(0))
	case kind == reflect.Map:
		key, entry := reflect.New(value.Type().Key()).Elem(), reflect.New(value.Type().Elem()).Elem()
		fill(t, key)
		fill(t, entry)
		value.Set(reflect.MakeMap(value.Type()))
		value.SetMapIndex(key, entry)
	case kind == reflect.Struct:
		for _, field := range value.Fields() {
			fill(t, field)
		}
	case kind == reflect.String:
		value.SetString("x")
	case kind == reflect.Bool:
		value.SetBool(true)
	case value.CanInt():
		value.SetInt(1)
	case value.CanUint():
		value.SetUint(1)
	case value.CanFloat():
		value.SetFloat(1)
	default:
		t.Fatalf("fill cannot set a %s; teach it the new kind", value.Type())
	}
}

// TestEveryFieldSurvivesMerge states each field of the model in one input only
// and expects it in the result whichever input that was. A field added to
// config.Config, or to a type the merge takes apart, fails here until layer
// handles it.
func TestEveryFieldSurvivesMerge(t *testing.T) {
	for field := range reflect.TypeFor[config.Config]().Fields() {
		stated := &config.Config{}
		fill(t, reflect.ValueOf(stated).Elem().FieldByIndex(field.Index))
		assertSurvives(t, field.Name, stated)
	}
	for field := range reflect.TypeFor[config.DiscoveryProtocols]().Fields() {
		protocols := &config.DiscoveryProtocols{}
		fill(t, reflect.ValueOf(protocols).Elem().FieldByIndex(field.Index))
		other := &config.Config{DiscoveryProtocols: &config.DiscoveryProtocols{}}
		for _, inputs := range [][2]*config.Config{
			{{DiscoveryProtocols: protocols}, other}, {other, {DiscoveryProtocols: protocols}},
		} {
			merged, _, err := layer(inputs[0], inputs[1])
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(merged.DiscoveryProtocols, protocols) {
				t.Errorf("DiscoveryProtocols.%s was lost", field.Name)
			}
		}
	}

	segment := config.Segment{}
	fill(t, reflect.ValueOf(&segment).Elem())
	sameTag := config.Segment{Tag: segment.Tag, Devices: []config.Device{{Name: "other"}}}
	merged, _, err := layer(
		&config.Config{Segments: []config.Segment{segment}},
		&config.Config{Segments: []config.Segment{sameTag}},
	)
	if err != nil {
		t.Fatal(err)
	}
	segment.Devices = append(segment.Devices, sameTag.Devices...)
	if !reflect.DeepEqual(merged.Segments, []config.Segment{segment}) {
		t.Errorf("merged segments = %+v, want %+v", merged.Segments, segment)
	}
}

func assertSurvives(t *testing.T, field string, stated *config.Config) {
	t.Helper()
	for side, inputs := range map[string][2]*config.Config{
		"base": {stated, {}}, "overlay": {{}, stated},
	} {
		merged, replaced, err := layer(inputs[0], inputs[1])
		if err != nil {
			t.Fatalf("%s only in the %s: %v", field, side, err)
		}
		got := reflect.ValueOf(merged).Elem().FieldByName(field).Interface()
		want := reflect.ValueOf(stated).Elem().FieldByName(field).Interface()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s stated only in the %s was lost: got %+v", field, side, got)
		}
		if len(replaced) != 0 {
			t.Errorf("%s stated only in the %s is reported as replaced: %v", field, side, replaced)
		}
	}
}

func parse(t *testing.T, document string) *config.Config {
	t.Helper()
	cfg, err := config.LoadYAMLBytes([]byte(document))
	if err != nil {
		t.Fatalf("load: %v\n%s", err, document)
	}
	return cfg
}

const smallScenario = `networks:
  - {name: lab, subnet: 10.99.0.0/24}
devices:
  - name: small
    type: host
    mac: "02:00:00:00:99:01"
    interfaces:
      - {name: eth0, network: lab, address: 10.99.0.1/24}
`

// TestMergedDocumentKeepsEveryAuthoredField runs the document that states every
// authored field through the whole merge, to the YAML the operator is handed.
func TestMergedDocumentKeepsEveryAuthoredField(t *testing.T) {
	t.Chdir(filepath.Join("..", "config"))
	data, err := os.ReadFile(filepath.Join("testdata", "every_field", "routed.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	full, small := parse(t, string(data)), parse(t, smallScenario)
	want, err := config.MarshalConfigYAML(full)
	if err != nil {
		t.Fatal(err)
	}

	for side, inputs := range map[string][2]*config.Config{
		"base": {full, small}, "overlay": {small, full},
	} {
		result, mergeErr := Merge(inputs[0], inputs[1], "", nil)
		if mergeErr != nil {
			t.Fatalf("full document as %s: %v", side, mergeErr)
		}
		left := strings.Split(string(result.YAML), "\n")
		for line := range strings.SplitSeq(string(want), "\n") {
			i := slices.Index(left, line)
			if i < 0 {
				t.Errorf("full document as %s: merged document lost %q", side, line)
				continue
			}
			left = slices.Delete(left, i, i+1)
		}
		if len(result.Replaced) != 0 {
			t.Errorf("nothing shares a name, yet replaced = %v", result.Replaced)
		}
	}
}

const baseScenario = `networks:
  - {name: users, subnet: 10.1.0.0/24}
  - {name: voice, subnet: 10.2.0.0/24}
attachments:
  - {name: tester, connect: users}
discovery_protocols:
  lldp: {enabled: true, interval: 30}
  cdp: {enabled: true, interval: 60}
capture_playbacks:
  - {file_name: base.pcap}
devices:
  - name: r1
    type: router
    mac: "02:00:00:00:00:01"
    interfaces:
      - {name: g0, network: users, address: 10.1.0.1/24}
      - {name: g1, network: voice, address: 10.2.0.1/24}
  - name: s1
    type: switch
    mac: "02:00:00:00:00:02"
    interfaces:
      - {name: g0, network: users, address: 10.1.0.2/24}
behavior_timelines:
  - name: outage
    repeat_count: 1
    phases:
      - {name: down, duration_ms: 1000, reset: true, faults: [{device: s1, interface: g0, type: link_down, value: 1}]}
`

func names[T any](entries []T, name func(T) string) []string {
	out := make([]string, len(entries))
	for i, entry := range entries {
		out[i] = name(entry)
	}
	return out
}

func deviceNames(devices []config.Device) []string {
	return names(devices, func(d config.Device) string { return d.Name })
}

func TestMergeLayersRoutedScenarios(t *testing.T) {
	overlay := `networks:
  - {name: guest, subnet: 10.3.0.0/24}
  - {name: voice, subnet: 10.2.0.0/23}
attachments:
  - {name: guest-tester, connect: guest}
discovery_protocols:
  cdp: {enabled: false, interval: 90}
capture_playbacks:
  - {file_name: overlay.pcap}
devices:
  - name: z9
    type: host
    mac: "02:00:00:00:00:09"
    interfaces: [{name: g0, network: guest, address: 10.3.0.9/24}]
  - name: s1
    type: switch
    mac: "02:00:00:00:00:12"
    interfaces: [{name: g0, network: guest, address: 10.3.0.2/24}]
  - name: a1
    type: host
    mac: "02:00:00:00:00:0a"
    interfaces: [{name: g0, network: guest, address: 10.3.0.10/24}]
`
	// The base router must agree with the widened voice subnet.
	base := strings.Replace(baseScenario, "10.2.0.1/24", "10.2.0.1/23", 1)

	result, err := Merge(parse(t, base), parse(t, overlay), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := parse(t, string(result.YAML))

	if got := deviceNames(cfg.Devices); !slices.Equal(got, []string{"r1", "s1", "z9", "a1"}) {
		t.Errorf("devices = %v, want the base's order then the overlay's", got)
	}
	networks := names(cfg.Networks, func(n config.Network) string { return n.Name + " " + n.Subnet })
	if !slices.Equal(networks, []string{"users 10.1.0.0/24", "voice 10.2.0.0/23", "guest 10.3.0.0/24"}) {
		t.Errorf("networks = %v", networks)
	}
	attachments := names(cfg.Attachments, func(a config.LogicalAttachment) string { return a.Name })
	if !slices.Equal(attachments, []string{"tester", "guest-tester"}) {
		t.Errorf("attachments = %v", attachments)
	}
	if len(cfg.BehaviorTimelines) != 1 || cfg.CapturePlayback.FileName != "overlay.pcap" {
		t.Errorf("timelines = %v, playback = %v", cfg.BehaviorTimelines, cfg.CapturePlayback)
	}
	if cfg.DiscoveryProtocols.LLDP.Interval != 30 || cfg.DiscoveryProtocols.CDP.Interval != 90 {
		t.Errorf("discovery = %+v", cfg.DiscoveryProtocols)
	}

	want := []Replacement{
		{"capture_playbacks", ""}, {"discovery_protocols", "cdp"}, {"networks", "voice"}, {"devices", "s1"},
	}
	if !slices.Equal(result.Replaced, want) {
		t.Errorf("replaced = %v, want %v", result.Replaced, want)
	}
}

func TestMergeOverItselfReplacesNothing(t *testing.T) {
	result, err := Merge(parse(t, baseScenario), parse(t, baseScenario), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Replaced) != 0 || len(result.Config.Devices) != 2 {
		t.Errorf("replaced = %v, devices = %d", result.Replaced, len(result.Config.Devices))
	}
}

func TestMergeRefusesConflicts(t *testing.T) {
	tests := []struct {
		name, base, overlay, want string
	}{
		{
			name:    "two devices claim one address",
			base:    `devices: [{name: a, type: host, mac: "02:00:00:00:00:01", ips: [10.0.0.1]}]`,
			overlay: `devices: [{name: b, type: host, mac: "02:00:00:00:00:02", ips: [10.0.0.1]}]`,
			want:    "10.0.0.1",
		},
		{
			name: "the replacement lacks the interface a base timeline targets",
			base: baseScenario,
			overlay: `networks: [{name: users, subnet: 10.1.0.0/24}]
devices:
  - {name: s1, type: switch, mac: "02:00:00:00:00:02", interfaces: [{name: g9, network: users, address: 10.1.0.2/24}]}
`,
			want: `interface "g0"`,
		},
		{
			name: "one name in two segments",
			base: `segments:
  - {tag: 10, devices: [{name: a, type: host, mac: "02:00:00:00:00:01", ips: [10.0.0.1]}]}`,
			overlay: `segments:
  - {tag: 20, devices: [{name: a, type: host, mac: "02:00:00:00:00:02", ips: [10.0.0.2]}]}`,
			want: "uplicate device name",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := Merge(parse(t, tt.base), parse(t, tt.overlay), "", nil)
			if _, isConflict := errors.AsType[*ConflictError](err); !isConflict {
				t.Fatalf("Merge() = %v, %v, want a ConflictError", result, err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not name %q", err, tt.want)
			}
		})
	}
}

func TestMergeSegments(t *testing.T) {
	device := func(name string, id int) string {
		return fmt.Sprintf(`{name: %s, type: host, mac: "02:00:00:00:00:%02d", ips: [10.0.0.%d]}`, name, id, id)
	}
	segmented := parse(t, "segments:\n"+
		"  - {tag: untagged, devices: ["+device("native", 1)+"]}\n"+
		"  - {tag: 20, devices: ["+device("voice", 2)+"]}\n")

	overlay := parse(t, "segments:\n"+
		"  - {tag: 30, devices: ["+device("guest", 3)+"]}\n"+
		"  - {tag: 20, devices: ["+device("voice", 4)+", "+device("phone", 5)+"]}\n")
	result, err := Merge(segmented, overlay, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	got := names(result.Config.Segments, func(s config.Segment) string {
		return fmt.Sprint(s.Tag, deviceNames(s.Devices))
	})
	if !slices.Equal(got, []string{"0 [native]", "20 [voice phone]", "30 [guest]"}) {
		t.Errorf("segments = %v", got)
	}
	if !slices.Equal(result.Replaced, []Replacement{{"segments[20].devices", "voice"}}) {
		t.Errorf("replaced = %v", result.Replaced)
	}

	flat := parse(t, "devices: ["+device("extra", 6)+"]")
	result, err = Merge(segmented, flat, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	got = deviceNames(result.Config.Segments[0].Devices)
	if !slices.Equal(got, []string{"native", "extra"}) {
		t.Errorf("untagged segment = %v, want the plain devices added to it", got)
	}
}

func TestMergeIncludePath(t *testing.T) {
	walk := []config.Device{{Name: "a", SNMPConfig: config.SNMPConfig{WalkFile: "x.walk"}}}
	root := t.TempDir()
	outside := filepath.VolumeName(root) + string(filepath.Separator) + "elsewhere"
	tests := []struct {
		name                 string
		base, overlay        string
		baseUses, overlayUse bool
		want                 string
		conflict             bool
	}{
		{"same", "w", "w", true, true, "w", false},
		{"only the base reads walks", "w", "v", true, false, "w", false},
		{"only the overlay reads walks", "w", "", false, true, "", false},
		{"nobody reads walks", "w", "", false, false, "w", false},
		{"one names none", "", "w", true, true, "", false},
		{"relative siblings", "w/a", "w/b", true, true, "w", false},
		{"relative strangers", "a", "b", true, true, "", false},
		{"absolute siblings", filepath.Join(root, "a"), filepath.Join(root, "b"), true, true, root, false},
		{"absolute strangers", root, outside, true, true, "", true},
		{"absolute and relative", root, "w", true, true, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base, overlay := &config.Config{IncludePath: tt.base}, &config.Config{IncludePath: tt.overlay}
			if tt.baseUses {
				base.Devices = walk
			}
			if tt.overlayUse {
				overlay.Devices = walk
			}
			got, err := mergeIncludePath(base, overlay)
			if (err != nil) != tt.conflict || got != filepath.FromSlash(tt.want) {
				t.Errorf("mergeIncludePath() = %q, %v, want %q, conflict %v", got, err, tt.want, tt.conflict)
			}
		})
	}
}
