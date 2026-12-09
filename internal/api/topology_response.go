package api

import (
	"cmp"
	"slices"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/topology"
)

// topologyNodeResponse is one device on the topology canvas, carrying what the
// node draws and filters on. The page used to fetch the whole device list
// beside the graph for these four fields.
type topologyNodeResponse struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	IPs       []string `json:"ips"`
	Protocols []string `json:"protocols"`
	// Site is the pack's `properties.site`, which the canvas groups by.
	Site string `json:"site,omitempty"`
}

type topologyResponse struct {
	Nodes []topologyNodeResponse `json:"nodes"`
	Links []topology.Link        `json:"links"`
}

// newTopologyResponse describes graph's nodes from cfg, in config order so a
// layout of the same scenario is the same layout on every poll. A node the
// config does not declare (the far end of a trunk to an external device) has
// only its name and type, and follows the declared ones by name.
func newTopologyResponse(cfg *config.Config, graph topology.Graph) topologyResponse {
	declared := make(map[string]int)
	var devices []config.Device
	if cfg != nil {
		devices = cfg.Devices
	}
	for index := range devices {
		declared[devices[index].Name] = index
	}

	nodes := make([]topologyNodeResponse, 0, len(graph.Nodes))
	for _, node := range graph.Nodes {
		entry := topologyNodeResponse{Name: node.Name, Type: node.Type, IPs: []string{}, Protocols: []string{}}
		if index, ok := declared[node.Name]; ok {
			device := &devices[index]
			entry.IPs = ipAddressesToStrings(device.IPAddresses)
			entry.Protocols = getDeviceProtocols(device)
			entry.Site = device.Properties["site"]
		}
		nodes = append(nodes, entry)
	}
	order := func(name string) int {
		if index, ok := declared[name]; ok {
			return index
		}
		return len(devices)
	}
	slices.SortFunc(nodes, func(a, b topologyNodeResponse) int {
		return cmp.Or(cmp.Compare(order(a.Name), order(b.Name)), cmp.Compare(a.Name, b.Name))
	})

	links := graph.Links
	if links == nil {
		links = []topology.Link{}
	}
	return topologyResponse{Nodes: nodes, Links: links}
}
