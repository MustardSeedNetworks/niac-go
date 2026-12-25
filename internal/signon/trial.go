// SPDX-License-Identifier: BUSL-1.1

package signon

import (
	"encoding/binary"
	"errors"
	"net"
	"os"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/dot11"
	"github.com/MustardSeedNetworks/niac-go/internal/wpa"
)

// The trial takes its passphrase from the environment. Never merged.

// TrialPassphrase is empty without a trial.
func TrialPassphrase() string { return os.Getenv("NIAC_TRIAL_PASSPHRASE") }

// TrialGroup is the group key, the same for the daemon and the desk.
func TrialGroup() []byte {
	key, err := wpa.NewMaster(TrialPassphrase(), "group")
	if err != nil {
		return nil
	}
	return key[:len(wpa.Key{})]
}

const (
	handshakeWait  = time.Second
	handshakeTries = 4
	etherHeader    = 14
	etherEAPOL     = 0x888e
)

type proof struct {
	*wpa.Handshake

	tries int
	timer *time.Timer
}

func (d *Desk) beginHandshake(p *post, request dot11.Request) {
	master, err := wpa.NewMaster(TrialPassphrase(), p.Beacon.SSID)
	if err != nil {
		logging.Warningf("trial: %v", err)
		return
	}
	mac := request.Client.String()
	joined := p.joined[mac]
	joined.proof = &proof{Handshake: wpa.Begin(
		master, p.Beacon.BSSID, request.Client, dot11.Security(), request.Security, wpa.Key(TrialGroup()),
	)}
	p.joined[mac] = joined
	d.challenge(p, request.Client, joined.proof)
}

// challenge sends the current message, and again until it is answered. Caller
// holds d.mu.
func (d *Desk) challenge(p *post, client net.HardwareAddr, current *proof) {
	if current.tries++; current.tries > handshakeTries {
		logging.Warningf("Wi-Fi: %s did not finish the handshake with %s", client, p.Device)
		d.turnOut(p, client.String(), dot11.ReasonHandshake)
		return
	}
	header := binary.BigEndian.AppendUint16(slices.Concat(client, p.Beacon.BSSID), etherEAPOL)
	if err := p.Radio.SendTraffic(append(header, current.Next()...)); err != nil {
		logging.Warningf("trial: send: %v", err)
	}
	current.timer = time.AfterFunc(handshakeWait, func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if !d.closed() && !p.lost && p.joined[client.String()].proof == current && current.timer != nil {
			d.challenge(p, client, current)
		}
	})
}

// handshake takes the frames that belong to one, and keeps back everything
// else of a client that has not finished it.
func (d *Desk) handshake(p *post, frame []byte) bool {
	if len(frame) < etherHeader {
		return true
	}
	if binary.BigEndian.Uint16(frame[12:]) != etherEAPOL {
		return false // the kernel passes nothing else on before Trust
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	client := net.HardwareAddr(slices.Clone(frame[6:12]))
	current := p.joined[client.String()].proof
	if current == nil || current.timer == nil {
		return true
	}
	done, err := current.Receive(frame[etherHeader:])
	switch {
	case errors.Is(err, wpa.ErrIgnored), errors.Is(err, wpa.ErrPassphrase):
		logging.Warningf("trial: %s: %v", client, err) // the timer asks again
		return true
	case err != nil:
		d.turnOut(p, client.String(), dot11.ReasonHandshake)
		return true
	}
	current.timer.Stop()
	current.timer = nil
	if !done {
		current.tries = 0
		d.challenge(p, client, current)
		return true
	}
	key := current.Traffic()
	if err = p.Radio.Trust(client, key[:]); err != nil {
		logging.Warningf("trial: %v", err)
		d.turnOut(p, client.String(), dot11.ReasonHandshake)
		return true
	}
	logging.Infof("Wi-Fi: %s proved the passphrase on %s", client, p.Device)
	return true
}
