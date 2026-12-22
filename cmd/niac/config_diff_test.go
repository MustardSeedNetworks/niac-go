package main

import (
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

// stateField sets value, and what it holds, to something other than its zero.
func stateField(t *testing.T, value reflect.Value) {
	t.Helper()
	if value.Type() == reflect.TypeFor[netip.Addr]() {
		value.Set(reflect.ValueOf(netip.MustParseAddr("192.0.2.1")))
		return
	}
	kind := value.Kind()
	switch {
	case kind == reflect.Pointer:
		value.Set(reflect.New(value.Type().Elem()))
		stateField(t, value.Elem())
	case kind == reflect.Slice:
		value.Set(reflect.MakeSlice(value.Type(), 1, 1))
		stateField(t, value.Index(0))
	case kind == reflect.Map:
		key, entry := reflect.New(value.Type().Key()).Elem(), reflect.New(value.Type().Elem()).Elem()
		stateField(t, key)
		stateField(t, entry)
		value.Set(reflect.MakeMap(value.Type()))
		value.SetMapIndex(key, entry)
	case kind == reflect.Struct:
		for field, stated := range value.Fields() {
			// A block marked Inherited is the fleet's, which is compared there.
			if field.Name != "Inherited" {
				stateField(t, stated)
			}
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
		t.Fatalf("stateField cannot set a %s; teach it the new kind", value.Type())
	}
}

// TestConfigDiffComparesEveryField states each field of the model in one
// scenario only and expects the diff to name it. A field added to
// config.Config, or to a type its lists hold, fails here until it is compared.
func TestConfigDiffComparesEveryField(t *testing.T) {
	differs := func(path string, first, second *config.Config) {
		t.Helper()
		one, err := scenarioDocument(first, "/scenarios")
		if err != nil {
			t.Fatal(err)
		}
		other, err := scenarioDocument(second, "/scenarios")
		if err != nil {
			t.Fatal(err)
		}
		if len(diffScenarios(one, other)) == 0 || len(diffScenarios(other, one)) == 0 {
			t.Errorf("a difference in %s is not reported", path)
		}
	}
	for field := range reflect.TypeFor[config.Config]().Fields() {
		stated := &config.Config{}
		stateField(t, reflect.ValueOf(stated).Elem().FieldByIndex(field.Index))
		differs(field.Name, &config.Config{}, stated)
	}
	for field := range reflect.TypeFor[config.Network]().Fields() {
		network := config.Network{}
		stateField(t, reflect.ValueOf(&network).Elem().FieldByIndex(field.Index))
		differs("Network."+field.Name,
			&config.Config{Networks: []config.Network{{}}}, &config.Config{Networks: []config.Network{network}})
	}
	for field := range reflect.TypeFor[config.LogicalAttachment]().Fields() {
		attachment := config.LogicalAttachment{}
		stateField(t, reflect.ValueOf(&attachment).Elem().FieldByIndex(field.Index))
		differs("LogicalAttachment."+field.Name,
			&config.Config{Attachments: []config.LogicalAttachment{{}}},
			&config.Config{Attachments: []config.LogicalAttachment{attachment}})
	}
	for field := range reflect.TypeFor[config.Segment]().Fields() {
		segment := config.Segment{}
		stateField(t, reflect.ValueOf(&segment).Elem().FieldByIndex(field.Index))
		differs("Segment."+field.Name,
			&config.Config{Segments: []config.Segment{{}}}, &config.Config{Segments: []config.Segment{segment}})
	}
	for field := range reflect.TypeFor[config.Device]().Fields() {
		device := config.Device{}
		stateField(t, reflect.ValueOf(&device).Elem().FieldByIndex(field.Index))
		differs("Device."+field.Name,
			&config.Config{Devices: []config.Device{{}}}, &config.Config{Devices: []config.Device{device}})
	}
	for field := range reflect.TypeFor[config.Interface]().Fields() {
		iface := config.Interface{}
		stateField(t, reflect.ValueOf(&iface).Elem().FieldByIndex(field.Index))
		differs("Interface."+field.Name,
			&config.Config{Devices: []config.Device{{Interfaces: []config.Interface{{}}}}},
			&config.Config{Devices: []config.Device{{Interfaces: []config.Interface{iface}}}})
	}
}

const diffBase = `
networks: [{name: users, subnet: 10.1.0.0/24}, {name: old, subnet: 10.9.0.0/24}]
attachments: [{name: tester, connect: users}]
devices:
  - name: r1
    type: router
    mac: "02:00:00:00:00:01"
    snmp_agent: {community: first-secret}
    interfaces: [{name: g0, network: users, address: 10.1.0.1/24}]
  - {name: gone, type: host, mac: "02:00:00:00:00:02"}
`

const diffChanged = `
networks: [{name: users, subnet: 10.1.0.0/16}, {name: new, subnet: 10.8.0.0/24}]
attachments: [{name: tester, connect: new}]
devices:
  - name: r1
    type: switch
    mac: "02:00:00:00:00:01"
    snmp_agent: {community: second-secret, sysname: core}
    interfaces: [{name: g0, network: users, address: 10.1.0.2/16}]
  - {name: added, type: host, mac: "02:00:00:00:00:03"}
`

func diffText(t *testing.T, first, second string) string {
	t.Helper()
	dir := t.TempDir()
	documents := make([]map[string]any, 0, 2)
	for i, text := range []string{first, second} {
		file := filepath.Join(dir, []string{"a.yaml", "b.yaml"}[i])
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		document, err := diffDocument(file)
		if err != nil {
			t.Fatal(err)
		}
		documents = append(documents, document)
	}

	return strings.Join(diffScenarios(documents[0], documents[1]), "\n")
}

func TestConfigDiffNamesEachDifference(t *testing.T) {
	want := `~ attachments[tester].connect: users -> new
~ devices[r1].interfaces[g0].address: 10.1.0.1/24 -> 10.1.0.2/16
~ devices[r1].snmp_agent.community: changed (value not shown)
~ devices[r1].snmp_agent.sysname: r1 -> core
~ devices[r1].type: router -> switch
- devices[gone]
+ devices[added]
~ networks[users].subnet: 10.1.0.0/24 -> 10.1.0.0/16
- networks[old]
+ networks[new]`
	if got := diffText(t, diffBase, diffChanged); got != want {
		t.Errorf("diff =\n%s\n\nwant\n%s", got, want)
	}
	if got := diffText(t, diffBase, diffBase); got != "" {
		t.Errorf("a file differs from itself:\n%s", got)
	}
}

func TestConfigDiffSegmentsAndOrder(t *testing.T) {
	const device = `{name: %, type: host, mac: "02:00:00:00:00:0%", ips: [10.1.0.%]}`
	host := func(id string) string { return strings.ReplaceAll(device, "%", id) }
	flat := func(ids ...string) string {
		hosts := make([]string, len(ids))
		for i, id := range ids {
			hosts[i] = "  - " + host(id)
		}
		return "devices:\n" + strings.Join(hosts, "\n") + "\n"
	}
	if got := diffText(t, flat("1", "2"), flat("2", "1")); got != "~ devices: the same entries in another order" {
		t.Errorf("reordered devices: %q", got)
	}

	segment := func(tag, id string) string { return "segments: [{tag: " + tag + ", devices: [" + host(id) + "]}]" }
	got := strings.Split(diffText(t, segment("20", "1"), segment("20", "2")), "\n")
	if !slices.Equal(got, []string{"- segments[20].devices[1]", "+ segments[20].devices[2]"}) {
		t.Errorf("segment devices: %q", got)
	}
}
