package protocols

import (
	"sync"

	"github.com/MustardSeedNetworks/niac-go/internal/cabling"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
)

// stackCabling carries what the wiring says about dead links to the device
// stores and SNMP agents they show in.
type stackCabling struct {
	*cabling.Graph

	// settling serializes the pushes. It is taken before any store lock, never
	// inside one.
	settling sync.Mutex
	stores   map[*config.Device]*devicestate.Store
	agents   map[*config.Device]*snmpAgentGroup
}

func newStackCabling(cfg *config.Config) *stackCabling {
	return &stackCabling{
		Graph:  cabling.New(cfg),
		stores: make(map[*config.Device]*devicestate.Store),
	}
}

// observe takes one device's dark ports. It runs under that device's store
// lock, so the far ends, which are other stores, are settled on a goroutine.
func (c *stackCabling) observe(device *config.Device, dark []string) {
	if c.SetDark(device, dark) {
		go c.settle()
	}
}

// settle pushes the current carrier state to every store and agent. Each push
// is a no-op where nothing changed, so it can run any number of times.
func (c *stackCabling) settle() {
	c.settling.Lock()
	defer c.settling.Unlock()
	c.settleHeld()
}

// hold keeps carrier changes from being pushed until the returned release, so replacing
// many devices' state one by one is not seen as links flapping between them.
func (c *stackCabling) hold() func() {
	c.settling.Lock()
	return func() {
		defer c.settling.Unlock()
		c.settleHeld()
	}
}

func (c *stackCabling) settleHeld() {
	lost, dead := c.PortState()
	for _, device := range c.Devices() {
		if store := c.stores[device]; store != nil && c.Wired(device) {
			store.SetCarrierLost(lost[device])
			c.agents[device].setDeadLinks(dead[device])
		}
	}
}

func (s *Stack) cutOffSender(pkt *Packet) bool {
	device, ok := pkt.Device.(*config.Device)
	return ok && s.cabling.CutOff(device)
}
