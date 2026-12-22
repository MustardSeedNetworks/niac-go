package snmp

import (
	"maps"
	"strconv"
	"strings"
	"sync"
)

// learnedPeer is a peer MAC the bridge learned on one of its trunk ports.
type learnedPeer struct {
	port       string
	mac        []byte
	vlan       int
	bridgePort int
}

// linkState is what an agent forgets while a link is dead: peers are those the
// bridge learned on its trunk ports, and withdrawn the neighbour rows held
// back, by remote index.
type linkState struct {
	mu        sync.Mutex
	dead      map[string]bool
	peers     []learnedPeer
	withdrawn map[int]map[string]*OIDValue
}

// SetDeadLinks withdraws what a switch forgets when a link dies, the LLDP and
// CDP neighbour on the port and the MAC address learned there, and brings it
// back for every port no longer in dead. A peer reached over two links stays
// learned on the one that is left.
func (a *Agent) SetDeadLinks(dead map[string]bool) {
	if a == nil || a.device == nil {
		return
	}
	a.links.mu.Lock()
	defer a.links.mu.Unlock()
	if maps.Equal(a.links.dead, dead) {
		return
	}
	a.updateNeighbourRows(dead)
	for _, peer := range a.links.peers {
		if dead[peer.port] {
			a.forgetPeer(peer)
		}
	}
	for _, peer := range a.links.peers {
		if !dead[peer.port] {
			a.learnPeer(peer)
		}
	}
	a.links.dead = maps.Clone(dead)
	a.mib.Reindex()
}

func (a *Agent) learnPeer(peer learnedPeer) {
	a.addLearnedFDBEntry(peer.mac, peer.bridgePort)
	if peer.vlan > 0 {
		a.addLearnedQBridgeFDBEntry(peer.vlan, peer.mac, peer.bridgePort)
	}
}

func (a *Agent) forgetPeer(peer learnedPeer) {
	index := macBytesToOIDIndex(peer.mac)
	for _, column := range []string{dot1dTpFdbAddress, dot1dTpFdbPort, dot1dTpFdbStatus} {
		a.mib.Delete(column + "." + index)
	}
	if peer.vlan > 0 {
		a.removeLearnedQBridgeFDBEntry(peer.vlan, peer.mac)
	}
}

func (a *Agent) updateNeighbourRows(dead map[string]bool) {
	if a.links.withdrawn == nil {
		a.links.withdrawn = make(map[int]map[string]*OIDValue)
	}
	remoteIndex := 0
	for portIndex, port := range discoveryPorts(a.device) {
		if !port.hasNeighbour() {
			continue
		}
		remoteIndex++
		held, withdrawn := a.links.withdrawn[remoteIndex]
		switch {
		case dead[port.trunk.Interface] && !withdrawn:
			row := strconv.Itoa(a.discoveryIfIndex(port.trunk.Interface, portIndex+1)) +
				"." + strconv.Itoa(remoteIndex)
			a.links.withdrawn[remoteIndex] = a.mib.takeRows(map[string]string{
				lldpRemTable + ".1.":  ".0." + row,
				cdpCacheTable + ".1.": "." + row,
			})
		case !dead[port.trunk.Interface] && withdrawn:
			for oid, value := range held {
				a.mib.Set(oid, value)
			}
			delete(a.links.withdrawn, remoteIndex)
		}
	}
}

// takeRows removes and returns every entry of the given table rows, keyed by
// the table entry's prefix and valued by the row's index suffix.
func (m *MIB) takeRows(rows map[string]string) map[string]*OIDValue {
	m.mu.Lock()
	defer m.mu.Unlock()
	taken := make(map[string]*OIDValue)
	for prefix, suffix := range rows {
		prefix = strings.TrimPrefix(prefix, ".")
		for oid, value := range m.entries {
			cell, inTable := strings.CutPrefix(oid, prefix)
			column, inRow := strings.CutSuffix(cell, suffix)
			if inTable && inRow && !strings.Contains(column, ".") {
				taken[oid] = value
				delete(m.entries, oid)
				m.dirty = true
			}
		}
	}
	return taken
}
