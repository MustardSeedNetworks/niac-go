// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/hostradio"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/dot11"
)

const radiosField = "radios"

// takeoverWait is how long a start watches its access points. NetworkManager
// takes an unprotected interface within a tenth of a second.
const takeoverWait = time.Second

// The 5 GHz channels shared with radar.
const (
	firstRadarChannel = 52
	lastRadarChannel  = 144
)

// radioOnAir is a started access point; hostradio.Running outside tests.
type radioOnAir interface {
	Kept(ctx context.Context) error
	Close() error
}

// onAir is the access points of one session.
type onAir []radioOnAir

func (radios onAir) stop() {
	for _, radio := range slices.Backward(radios) {
		if err := radio.Close(); err != nil {
			logging.Errorf("A Wi-Fi radio was not given back completely: %v", err)
		}
	}
}

func startHostRadio(
	ctx context.Context, ap hostradio.AccessPoint, ledger hostradio.Ledger,
) (radioOnAir, error) {
	running, err := hostradio.Start(ctx, ap, ledger)
	if err != nil {
		return nil, err
	}
	return running, nil
}

// assignRadios turns the request's radios into access points and refuses what
// could not go on air, before anything is started. A dry run has no radios to
// look at. Caller holds d.mu.
func (d *Daemon) assignRadios(
	req api.SimulationRequest, cfg *config.Config, dryRun bool,
) ([]hostradio.AccessPoint, error) {
	assigned := make([]hostradio.AccessPoint, 0, len(req.Radios))
	hosts := map[string]bool{req.Interface: true}
	authored := make(map[api.RadioBinding]bool, len(req.Radios))
	for _, binding := range req.Radios {
		radio, err := authoredRadio(cfg, binding)
		if err != nil {
			return nil, err
		}
		key := api.RadioBinding{Device: binding.Device, Interface: binding.Interface}
		if authored[key] {
			return nil, apierr.Invalid(radiosField,
				fmt.Sprintf("Radio %s of %s is assigned twice.", binding.Interface, binding.Device),
				"Name each radio once.")
		}
		if hosts[binding.HostInterface] {
			return nil, apierr.Invalid(radiosField,
				fmt.Sprintf("%s has more than one use in this start.", binding.HostInterface),
				"Give each radio a Wi-Fi interface of its own, apart from the scenario's interface.")
		}
		authored[key], hosts[binding.HostInterface] = true, true
		ap, err := accessPoint(radio, binding.HostInterface)
		if err != nil {
			return nil, err
		}
		if !dryRun {
			if err = d.radioRefusal(binding.HostInterface); err != nil {
				return nil, err
			}
			assigned = append(assigned, ap)
		}
	}
	return assigned, nil
}

func authoredRadio(cfg *config.Config, binding api.RadioBinding) (config.WiFiRadio, error) {
	for _, segment := range cfg.NormalizedSegments() {
		for index := range segment.Devices {
			device := &segment.Devices[index]
			if device.Name != binding.Device || device.WiFiConfig == nil {
				continue
			}
			for _, radio := range device.WiFiConfig.Radios {
				if radio.Interface == binding.Interface {
					return radio, nil
				}
			}
		}
	}
	return config.WiFiRadio{}, apierr.Invalid(radiosField,
		fmt.Sprintf("The scenario has no radio %s on a device %s.", binding.Interface, binding.Device),
		"Name a device with a `wifi` block and the interface of one of its radios.")
}

func accessPoint(radio config.WiFiRadio, host string) (hostradio.AccessPoint, error) {
	if radio.Band == "6GHz" {
		return hostradio.AccessPoint{}, apierr.Invalid(radiosField,
			fmt.Sprintf("Radio %s is on 6 GHz, which cannot go on the air yet.", radio.Interface),
			"Assign a 2.4 or 5 GHz radio. The 6 GHz radio still works in the model and in SNMP.")
	}
	bssid, err := net.ParseMAC(radio.BSSID)
	if err != nil {
		return hostradio.AccessPoint{}, fmt.Errorf("BSSID of %s: %w", radio.Interface, err)
	}
	band := dot11.Band(radio.Band)
	if band == dot11.Band5GHz && radio.Channel >= firstRadarChannel && radio.Channel <= lastRadarChannel {
		return hostradio.AccessPoint{}, apierr.Invalid(radiosField,
			fmt.Sprintf("Channel %d needs a check for radar before an access point may use it, which NIAC does not do.",
				radio.Channel),
			"Author a 5 GHz channel from 36 to 48 or from 149 up.")
	}
	frequency, err := dot11.FrequencyMHz(band, radio.Channel)
	if err != nil {
		return hostradio.AccessPoint{}, apierr.Invalid(radiosField,
			fmt.Sprintf("Channel %d does not exist in the %s band, so %s cannot send on it.",
				radio.Channel, radio.Band, host),
			"Author a channel of that band.")
	}
	head, tail, err := dot11.Beacon{SSID: radio.SSID, BSSID: bssid, Band: band, Channel: radio.Channel}.Frame()
	if err != nil {
		return hostradio.AccessPoint{}, fmt.Errorf("beacon of %s: %w", radio.Interface, err)
	}
	return hostradio.AccessPoint{
		Host: host, SSID: radio.SSID, BSSID: bssid, FrequencyMHz: frequency, TxPowerDBM: radio.TxPowerDBM,
		BeaconHead: head, BeaconTail: tail, BeaconInterval: dot11.BeaconInterval,
	}, nil
}

// radioRefusal reports why the host interface cannot be used: not approved,
// held by a running scenario, or not a free radio.
func (d *Daemon) radioRefusal(host string) error {
	report := fabric.CompilePhysicalBinding(d.bindingFromRequest(api.SimulationRequest{
		Interface: host, AttachmentMode: fabric.ModeDirect,
	}))
	if !report.Safe {
		denied := report.Diagnostics[0]
		return apierr.New(apierr.InterfaceNotApproved, denied.Message, denied.Hint).WithField(radiosField)
	}
	for id, active := range d.sessions.sessions {
		if active.Interface == host {
			return sessionConflict(id, "Interface "+host)
		}
	}
	if err := d.sessions.radioHeld(host); err != nil {
		return err
	}
	return hostRadioRefusal(host, d.checkRadio(context.Background(), host))
}

func hostRadioRefusal(host string, err error) error {
	refuse := func(code apierr.Code, message, hint string) error {
		return apierr.Wrap(err, code, message, hint).WithField(radiosField)
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, hostradio.ErrUnsupported):
		return refuse(apierr.Precondition, "Simulated radios need a Linux host.",
			"Start the scenario without radios. Everything else, SNMP and syslog of the access points "+
				"included, works here.")
	case errors.Is(err, hostradio.ErrNotWireless):
		return refuse(apierr.InterfaceNotFound, host+" is not a Wi-Fi interface of this host.",
			"`iw dev` lists the host's Wi-Fi interfaces.")
	case errors.Is(err, hostradio.ErrInUse):
		return refuse(apierr.Conflict, fmt.Sprintf("The radio of %s is in use: %v.", host, err),
			"Disconnect it from its network and stop what listens on it, or pick another radio. "+
				"NIAC does not interrupt the host's own Wi-Fi.")
	case errors.Is(err, hostradio.ErrNoAccessPoint):
		return refuse(apierr.Precondition, fmt.Sprintf("The radio of %s cannot be an access point.", host),
			"Use an adapter whose driver supports it: `iw phy` lists AP under supported interface modes.")
	case errors.Is(err, hostradio.ErrTakenOver):
		return refuse(apierr.Conflict,
			fmt.Sprintf("Another program took over the access point on %s right after its start.", host),
			"Tell the host's network manager to leave interfaces named niac* alone. For NetworkManager the Linux "+
				"package does it with /usr/lib/NetworkManager/conf.d/90-niac.conf: check that the file is there, "+
				"then run `systemctl reload NetworkManager`.")
	case errors.Is(err, hostradio.ErrSwitchedOff):
		return refuse(apierr.Precondition, fmt.Sprintf("The radio of %s is switched off.", host),
			"Switch it on with `rfkill unblock wifi`, or with the key or switch of this computer: "+
				"`rfkill list` shows which one holds it.")
	case errors.Is(err, hostradio.ErrChannelRefused):
		return refuse(apierr.Precondition, fmt.Sprintf("%s may not send on the authored channel: %v.", host, err),
			"The adapter lacks the channel, or this host's Wi-Fi country does not allow it. NIAC does not "+
				"change the country: `iw reg get` shows it. Channels 1, 6 and 11 work everywhere.")
	case errors.Is(err, os.ErrPermission):
		return refuse(apierr.PermissionDenied, "The daemon is not allowed to change "+host+".", captureAccessHint())
	}
	return fmt.Errorf("Wi-Fi interface %s: %w", host, err)
}

// startRadios puts every assigned radio on air, or none.
func (d *Daemon) startRadios(assigned []hostradio.AccessPoint) (onAir, error) {
	if len(assigned) == 0 {
		return nil, nil
	}
	ledger := d.radioLedger()
	started := make(onAir, 0, len(assigned))
	for _, ap := range assigned {
		radio, err := d.startRadio(context.Background(), ap, ledger)
		if err != nil {
			started.stop()
			return nil, hostRadioRefusal(ap.Host, err)
		}
		started = append(started, radio)
	}
	time.Sleep(takeoverWait)
	for index, ap := range assigned {
		if err := started[index].Kept(context.Background()); err != nil {
			started.stop()
			return nil, hostRadioRefusal(ap.Host, err)
		}
		logging.Successf("✓ %s announces %q as %s at %d MHz", ap.Host, ap.SSID, ap.BSSID, ap.FrequencyMHz)
	}
	return started, nil
}

// startResourcesAndRadios puts the radios on air last, once everything that
// can refuse without touching the host has agreed.
func (d *Daemon) startResourcesAndRadios(
	req api.SimulationRequest, cfg *config.Config, topology *fabric.Topology, dryRun bool, restore restoreRuntimeState,
) (simulationResources, error) {
	radios, err := d.assignRadios(req, cfg, dryRun)
	if err != nil {
		return simulationResources{}, err
	}
	resources, err := d.startResourcesForRequest(req, cfg, topology, dryRun, restore)
	if err != nil {
		return simulationResources{}, err
	}
	if resources.radios, err = d.startRadios(radios); err != nil {
		resources.stop()
		return simulationResources{}, err
	}
	return resources, nil
}
