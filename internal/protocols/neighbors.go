package protocols

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// Neighbor discovery protocol identifiers.
const (
	ProtocolLLDP = "LLDP" // Link Layer Discovery Protocol (IEEE 802.1AB)
	ProtocolCDP  = "CDP"  // Cisco Discovery Protocol
	ProtocolEDP  = "EDP"  // Extreme Discovery Protocol
	ProtocolFDP  = "FDP"  // Foundry Discovery Protocol
)

// Neighbor table constants.
const (
	// maxNeighborsPerDevice bounds what one simulated device lists, over all
	// four protocols. It is far more than any port sees.
	maxNeighborsPerDevice = 1024
	// maxNeighborText bounds each text of an entry, in octets. LLDP allows no
	// more (IEEE 802.1AB clause 8.5); the other three have no limit of their own.
	maxNeighborText = 255
)

// NeighborRecord represents a discovered network neighbor from LLDP/CDP/EDP/FDP protocols.
// json tags are explicit so /api/v1/neighbors emits snake_case fields
// the UI's toCamelCase converter recognises (was emitting raw
// PascalCase, which the frontend silently treated as undefined).
type NeighborRecord struct {
	Protocol          string        `json:"protocol"`
	LocalDevice       string        `json:"local_device"`
	RemoteDevice      string        `json:"remote_device"`
	RemotePort        string        `json:"remote_port"`
	RemoteChassisID   string        `json:"remote_chassis_id"`
	Description       string        `json:"description"`
	Capabilities      []string      `json:"capabilities"`
	ManagementAddress string        `json:"management_address"`
	LastSeen          time.Time     `json:"last_seen"`
	ExpireAt          time.Time     `json:"expire_at"`
	TTL               time.Duration `json:"ttl"`
}

type neighborTable struct {
	mu      sync.RWMutex
	entries map[string]map[string]*NeighborRecord
	// full names the devices that have turned a neighbor away since they last
	// took a new one, so the log says so once.
	full map[string]bool
}

func newNeighborTable() *neighborTable {
	return &neighborTable{
		entries: make(map[string]map[string]*NeighborRecord),
		full:    make(map[string]bool),
	}
}

func (t *neighborTable) reset() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.entries = make(map[string]map[string]*NeighborRecord)
	t.full = make(map[string]bool)
}

// upsert lists or refreshes a neighbor. A TTL of 0 is how a neighbor says that
// it leaves, and removes it. upsert reports false for a neighbor the device has
// no room for.
func (t *neighborTable) upsert(entry NeighborRecord) bool {
	if entry.LocalDevice == "" || entry.RemoteChassisID == "" {
		return true
	}
	for _, text := range []*string{
		&entry.RemoteDevice, &entry.RemotePort, &entry.RemoteChassisID, &entry.Description, &entry.ManagementAddress,
	} {
		*text = boundedNeighborText(*text)
	}
	for i, capability := range entry.Capabilities {
		entry.Capabilities[i] = boundedNeighborText(capability)
	}
	key := neighborKey(entry.Protocol, entry.RemoteChassisID, entry.RemotePort)

	t.mu.Lock()
	defer t.mu.Unlock()

	neighbors := t.entries[entry.LocalDevice]
	if entry.TTL <= 0 {
		delete(neighbors, key)
		return true
	}

	entry.LastSeen = time.Now().UTC()
	entry.ExpireAt = entry.LastSeen.Add(entry.TTL)

	previous, known := neighbors[key]
	if known && entry.Protocol == ProtocolEDP && entry.ManagementAddress == "" {
		entry.ManagementAddress = previous.ManagementAddress
	}
	if !known {
		if len(neighbors) >= maxNeighborsPerDevice {
			dropExpired(neighbors, entry.LastSeen)
		}
		if len(neighbors) >= maxNeighborsPerDevice {
			if !t.full[entry.LocalDevice] {
				t.full[entry.LocalDevice] = true
				logging.Infof("Neighbors: %s lists %d, further ones are only counted",
					entry.LocalDevice, maxNeighborsPerDevice)
			}
			return false
		}
		delete(t.full, entry.LocalDevice)
	}

	if neighbors == nil {
		neighbors = make(map[string]*NeighborRecord)
		t.entries[entry.LocalDevice] = neighbors
	}
	neighbors[key] = &entry
	return true
}

// setEDPAddress gives the listed ports of an EDP neighbor the address that it
// sent apart from them.
func (t *neighborTable) setEDPAddress(localDevice, chassisID, address string) {
	if t == nil || address == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, record := range t.entries[localDevice] {
		if record.Protocol == ProtocolEDP && record.RemoteChassisID == chassisID {
			record.ManagementAddress = address
		}
	}
}

// boundedNeighborText cuts what a frame says to maxNeighborText. The copy lets
// go of the longer text.
func boundedNeighborText(text string) string {
	if len(text) <= maxNeighborText {
		return text
	}
	return strings.Clone(strings.ToValidUTF8(text[:maxNeighborText], ""))
}

func dropExpired(neighbors map[string]*NeighborRecord, now time.Time) {
	for key, record := range neighbors {
		if now.After(record.ExpireAt) {
			delete(neighbors, key)
		}
	}
}

func (t *neighborTable) cleanupExpired() {
	now := time.Now().UTC()

	t.mu.Lock()
	defer t.mu.Unlock()

	for local, neighbors := range t.entries {
		dropExpired(neighbors, now)

		if len(neighbors) == 0 {
			delete(t.entries, local)
		}
	}
}

func (t *neighborTable) list() []NeighborRecord {
	t.mu.RLock()
	defer t.mu.RUnlock()

	var out []NeighborRecord

	for _, neighbors := range t.entries {
		for _, record := range neighbors {
			out = append(out, *record)
		}
	}

	return out
}

func neighborKey(protocol, chassis, port string) string {
	return fmt.Sprintf("%s|%s|%s", protocol, chassis, port)
}

func dedupStrings(values []string) []string {
	if len(values) == 0 {
		return values
	}

	seen := make(map[string]struct{}, len(values))

	out := make([]string, 0, len(values))

	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}

		if _, ok := seen[v]; ok {
			continue
		}

		seen[v] = struct{}{}

		out = append(out, v)
	}

	return out
}
