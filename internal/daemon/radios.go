// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/hostradio"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/dot11"
	"github.com/MustardSeedNetworks/niac-go/internal/signon"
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

// assignedRadio is an authored radio and the access point it becomes.
type assignedRadio struct {
	device, iface string
	beacon        dot11.Beacon
	ap            hostradio.AccessPoint
}

// onAir is the access points of one session and the desk that signs clients
// on there.
type onAir struct {
	radios   []signon.Radio
	desk     *signon.Desk
	warnings []fabric.Diagnostic
}

// failure names an access point that is on the air and answers nobody.
func (o onAir) failure() string {
	if o.desk == nil {
		return ""
	}
	return o.desk.Failure()
}

func (o onAir) stop() {
	if o.desk != nil {
		o.desk.Close()
	}
	for _, radio := range slices.Backward(o.radios) {
		if err := radio.Close(); err != nil {
			logging.Errorf("A Wi-Fi radio was not given back completely: %v", err)
		}
	}
	if o.desk != nil {
		o.desk.Wait()
	}
}

func startHostRadio(
	ctx context.Context, ap hostradio.AccessPoint, ledger hostradio.Ledger,
) (signon.Radio, error) {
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
	req api.SimulationRequest, cfg *config.Config, topology *fabric.Topology, dryRun bool,
) ([]assignedRadio, error) {
	assigned := make([]assignedRadio, 0, len(req.Radios))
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
		if err = radioNetworkRefusal(cfg, topology, binding.Device); err != nil {
			return nil, err
		}
		beacon, ap, err := accessPoint(radio, binding.HostInterface)
		if err != nil {
			return nil, err
		}
		if !dryRun {
			if err = d.radioRefusal(binding.HostInterface); err != nil {
				return nil, err
			}
			assigned = append(assigned, assignedRadio{
				device: binding.Device, iface: binding.Interface, beacon: beacon, ap: ap,
			})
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

// radioNetworkRefusal reports why the clients of this access point would reach
// nothing. An access point puts them on the network its cable is on, and a
// session carries real traffic for one network only, the one it is attached to.
func radioNetworkRefusal(cfg *config.Config, topology *fabric.Topology, device string) error {
	if !fabric.IsRouted(cfg) {
		tagged := func(device config.Device) bool { return device.VLAN > 0 }
		if len(cfg.Segments) == 0 && !slices.ContainsFunc(cfg.Devices, tagged) {
			return nil
		}
		return apierr.Invalid(
			radiosField,
			"This scenario sorts its devices by VLAN, and Wi-Fi clients send without one, so nothing would answer them.",
			"Author `networks` and an `attachments` entry on the access point's network, and start with that attachment.",
		)
	}
	if topology.Binding.Network == "" {
		return nil // the scenario itself was refused, which a check reports beside this
	}
	for _, iface := range topology.Interfaces {
		if iface.Device == device && iface.Network == topology.Binding.Network {
			return nil
		}
	}
	return apierr.Invalid(radiosField,
		fmt.Sprintf("%s has no interface on network %s, the one this start is attached to, so its Wi-Fi clients "+
			"would reach nothing.", device, topology.Binding.Network),
		"Give the access point an address on that network, or start with an attachment on the access point's network.")
}

func accessPoint(radio config.WiFiRadio, host string) (dot11.Beacon, hostradio.AccessPoint, error) {
	if radio.Band == "6GHz" {
		return dot11.Beacon{}, hostradio.AccessPoint{}, apierr.Invalid(radiosField,
			fmt.Sprintf("Radio %s is on 6 GHz, which cannot go on the air yet.", radio.Interface),
			"Assign a 2.4 or 5 GHz radio. The 6 GHz radio still works in the model and in SNMP.")
	}
	bssid, err := net.ParseMAC(radio.BSSID)
	if err != nil {
		return dot11.Beacon{}, hostradio.AccessPoint{}, fmt.Errorf("BSSID of %s: %w", radio.Interface, err)
	}
	band := dot11.Band(radio.Band)
	if band == dot11.Band5GHz && radio.Channel >= firstRadarChannel && radio.Channel <= lastRadarChannel {
		return dot11.Beacon{}, hostradio.AccessPoint{}, apierr.Invalid(radiosField,
			fmt.Sprintf("Channel %d needs a check for radar before an access point may use it, which NIAC does not do.",
				radio.Channel),
			"Author a 5 GHz channel from 36 to 48 or from 149 up.")
	}
	frequency, err := dot11.FrequencyMHz(band, radio.Channel)
	if err != nil {
		return dot11.Beacon{}, hostradio.AccessPoint{}, apierr.Invalid(radiosField,
			fmt.Sprintf("Channel %d does not exist in the %s band, so %s cannot send on it.",
				radio.Channel, radio.Band, host),
			"Author a channel of that band.")
	}
	beacon := dot11.Beacon{SSID: radio.SSID, BSSID: bssid, Band: band, Channel: radio.Channel}
	var group []byte
	if signon.TrialPassphrase() != "" {
		beacon.Secured, group = true, signon.TrialGroup()
	}
	head, tail, err := beacon.Frame()
	if err != nil {
		return dot11.Beacon{}, hostradio.AccessPoint{}, fmt.Errorf("beacon of %s: %w", radio.Interface, err)
	}
	return beacon, hostradio.AccessPoint{
		Host: host, SSID: radio.SSID, BSSID: bssid, FrequencyMHz: frequency, TxPowerDBM: radio.TxPowerDBM,
		BeaconHead: head, BeaconTail: tail, BeaconInterval: dot11.BeaconInterval,
		GroupKey: group,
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
	case errors.Is(err, hostradio.ErrOwnSignOn):
		return refuse(apierr.Precondition,
			fmt.Sprintf("The driver of %s signs clients on by itself, so NIAC cannot decide who joins.", host),
			"Use another adapter, one whose driver leaves it to programs.")
	case errors.Is(err, hostradio.ErrTakenOver):
		return refuse(apierr.Conflict,
			fmt.Sprintf("Another program took over the access point on %s right after its start.", host),
			"Tell the host's network manager to leave interfaces named niac* alone. For NetworkManager the Linux "+
				"package does it with /usr/lib/NetworkManager/conf.d/90-niac.conf: check that the file is there, "+
				"then run `systemctl reload NetworkManager`.")
	case errors.Is(err, hostradio.ErrNotApart):
		return refuse(apierr.Conflict,
			fmt.Sprintf("This host and the Wi-Fi clients on %s would not be kept apart: %v.", host, err),
			"Keep programs that set queues or filters away from interfaces named niac*. For systemd-networkd the "+
				"Linux package does it with /usr/lib/systemd/network/05-niac.network: check that the file is there, "+
				"then run `networkctl reload`.")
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

// startRadios puts every assigned radio on air, or none, and lets clients in.
func (d *Daemon) startRadios(assigned []assignedRadio, cfg *config.Config, model signon.Model) (onAir, error) {
	if len(assigned) == 0 {
		return onAir{}, nil
	}
	ledger := d.radioLedger()
	started := onAir{warnings: radioWarnings(assigned, cfg)}
	for _, radio := range assigned {
		running, err := d.startRadio(context.Background(), radio.ap, ledger)
		if err != nil {
			started.stop()
			return onAir{}, hostRadioRefusal(radio.ap.Host, err)
		}
		started.radios = append(started.radios, running)
	}
	time.Sleep(takeoverWait)
	posts := make([]signon.Post, 0, len(assigned))
	for index, radio := range assigned {
		if err := started.radios[index].Kept(context.Background()); err != nil {
			started.stop()
			return onAir{}, hostRadioRefusal(radio.ap.Host, err)
		}
		logging.Successf("✓ %s announces %q as %s at %d MHz",
			radio.ap.Host, radio.ap.SSID, radio.ap.BSSID, radio.ap.FrequencyMHz)
		posts = append(posts, signon.Post{
			Device: radio.device, Interface: radio.iface, Beacon: radio.beacon, Radio: started.radios[index],
		})
	}
	for _, warning := range started.warnings {
		logging.Warningf("%s %s", warning.Message, warning.Hint)
	}
	started.desk = signon.Open(model, scenarioAddresses(cfg), posts)
	return started, nil
}

// radioWarnings is what to know before a start puts radios on the air.
func radioWarnings(assigned []assignedRadio, cfg *config.Config) []fabric.Diagnostic {
	if len(assigned) == 0 {
		return nil
	}
	warnings := []fabric.Diagnostic{openNetworkWarning(assigned)}
	if outside := protocols.PassedOutside(cfg); len(outside) > 0 {
		warnings = append(warnings, fabric.Diagnostic{
			Code:  fabric.CodeWiredOnlyServices,
			Field: radiosField,
			Message: "Wi-Fi clients do not get what these devices pass on to real computers: " +
				strings.Join(outside, ", ") + ".",
			Hint: "Only wired clients do, because anyone in radio range can join. For names that Wi-Fi clients " +
				"need, add records to a DNS server of the scenario.",
		})
	}
	return warnings
}

// openNetworkWarning says what a radio on the air means for whoever is near.
func openNetworkWarning(assigned []assignedRadio) fabric.Diagnostic {
	networks := make([]string, 0, len(assigned))
	for _, radio := range assigned {
		networks = append(networks, strconv.Quote(radio.ap.SSID))
	}
	slices.Sort(networks)
	return fabric.Diagnostic{
		Code:  fabric.CodeOpenNetwork,
		Field: radiosField,
		Message: "Anyone in radio range can join the Wi-Fi network " +
			strings.Join(slices.Compact(networks), ", ") + ": it has no password.",
		Hint: "Use names that no network nearby has, or test where only your own equipment is in range. " +
			"Stop the scenario to take it off the air.",
	}
}

// scenarioAddresses is every MAC address the scenario uses itself, which a
// client on the air may not take: its devices, their radios and the clients it
// models.
func scenarioAddresses(cfg *config.Config) map[string]bool {
	taken := make(map[string]bool)
	add := func(address string) {
		if mac, err := net.ParseMAC(address); err == nil {
			taken[mac.String()] = true
		}
	}
	for _, segment := range cfg.NormalizedSegments() {
		for index := range segment.Devices {
			device := &segment.Devices[index]
			add(device.MACAddress.String())
			if device.WiFiConfig == nil {
				continue
			}
			for _, radio := range device.WiFiConfig.Radios {
				add(radio.BSSID)
				for _, client := range radio.Clients {
					add(client.MAC)
				}
			}
		}
	}
	return taken
}

// startResourcesAndRadios puts the radios on air last, once everything that
// can refuse without touching the host has agreed.
func (d *Daemon) startResourcesAndRadios(
	req api.SimulationRequest, cfg *config.Config, topology *fabric.Topology, dryRun bool, restore restoreRuntimeState,
) (simulationResources, error) {
	radios, err := d.assignRadios(req, cfg, topology, dryRun)
	if err != nil {
		return simulationResources{}, err
	}
	resources, err := d.startResourcesForRequest(req, cfg, topology, dryRun, restore)
	if err != nil {
		return simulationResources{}, err
	}
	if resources.radios, err = d.startRadios(radios, cfg, resources.stack); err != nil {
		resources.stop()
		return simulationResources{}, err
	}
	return resources, nil
}
