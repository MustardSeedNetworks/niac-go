package api

import (
	"net"
	"reflect"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/topology"
)

// The topology carries what the canvas draws, so the page needs no device list
// beside it, and lists the nodes in config order so a poll lays out the same.
func TestNewTopologyResponseDescribesNodesInConfigOrder(t *testing.T) {
	cfg := &config.Config{Devices: []config.Device{
		{
			Name: "core", Type: "router",
			IPAddresses: []net.IP{net.ParseIP("10.0.0.1")},
			LLDPConfig:  &config.LLDPConfig{Enabled: true},
			Properties:  map[string]string{"site": "COS"},
		},
		{Name: "access", Type: "switch"},
	}}
	graph := topology.Graph{Nodes: []topology.Node{
		{Name: "peer", Type: "external"},
		{Name: "access", Type: "switch"},
		{Name: "core", Type: "router"},
	}}

	got := newTopologyResponse(cfg, graph)

	want := []topologyNodeResponse{
		{Name: "core", Type: "router", IPs: []string{"10.0.0.1"}, Protocols: []string{"LLDP"}, Site: "COS"},
		{Name: "access", Type: "switch", IPs: []string{}, Protocols: []string{}},
		{Name: "peer", Type: "external", IPs: []string{}, Protocols: []string{}},
	}
	if !reflect.DeepEqual(got.Nodes, want) {
		t.Errorf("nodes = %+v, want %+v", got.Nodes, want)
	}
	if got.Links == nil {
		t.Error("links = nil, want an empty list")
	}
}
