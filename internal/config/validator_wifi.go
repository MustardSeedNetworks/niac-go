package config

import (
	"fmt"
	"net"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

const (
	// maxSSIDOctets is the size of dot11DesiredSSID.
	maxSSIDOctets = 32

	// wifiRadioInterfaceType is the interface type a radio must be declared
	// as. It is the vocabulary IF-MIB reports as ieee80211(71); the dot11
	// tables are indexed by that interface's ifIndex.
	wifiRadioInterfaceType = "ieee80211"
)

// Bounds on what an associated station reports. The signal floor is below any
// usable receive sensitivity and the ceiling is a station on top of the AP, so
// a sign slip or a milliwatt value is caught rather than replayed.
const (
	minClientSignalDBM = -100
	maxClientSignalDBM = -20

	// maxSignalQualityPct is the percentage cDot11ClientSigQuality is defined
	// in.
	maxSignalQualityPct = 100
)

// Channel numbering per band. A band's range is the whole numbering, not a
// per-domain channel plan: which channels a country permits is a regulatory
// question the scenario does not model, and rejecting a channel that is legal
// somewhere would be worse than accepting one that is illegal here.
const (
	firstChannel24GHz = 1
	lastChannel24GHz  = 14
	firstChannel5GHz  = 32
	lastChannel5GHz   = 177
	firstChannel6GHz  = 1
	lastChannel6GHz   = 233
)

// channelRange is the first and last channel number of one band.
type channelRange struct {
	first int
	last  int
}

func wifiChannelRange(band string) (channelRange, bool) {
	switch band {
	case "2.4GHz":
		return channelRange{first: firstChannel24GHz, last: lastChannel24GHz}, true
	case "5GHz":
		return channelRange{first: firstChannel5GHz, last: lastChannel5GHz}, true
	case "6GHz":
		return channelRange{first: firstChannel6GHz, last: lastChannel6GHz}, true
	default:
		return channelRange{}, false
	}
}

// WiFiBands returns the bands a radio may be authored in, in the order the
// schema publishes them.
func WiFiBands() []string {
	return []string{"2.4GHz", "5GHz", "6GHz"}
}

// validateWiFi checks one device's radios. BSSID uniqueness is not here: it
// spans the whole scenario, so validateWiFiBSSIDs does it once the roster is
// known.
func (v *Validator) validateWiFi(device *Device, prefix string, knownNames map[string]bool) {
	wifi := device.WiFiConfig
	if wifi == nil {
		return
	}

	prefix += ".wifi"
	v.validateWiFiController(device, prefix, knownNames)
	if len(wifi.Radios) == 0 {
		v.addError(prefix+".radios", i18n.FoundWiFiRadiosMissing, nil)

		return
	}

	radioInterfaces := radioInterfacesByName(device)
	claimed := make(map[string]int, len(wifi.Radios))
	for index := range wifi.Radios {
		v.validateWiFiRadio(
			&wifi.Radios[index],
			fmt.Sprintf("%s.radios[%d]", prefix, index),
			radioInterfaces,
			claimed,
		)
	}
}

// validateWiFiController checks the controller an AP names. It has to be
// another device of the scenario: the controller is where the AP's row is
// reported, so naming a device that does not exist leaves the AP unreported
// rather than merely unjoined.
func (v *Validator) validateWiFiController(device *Device, prefix string, knownNames map[string]bool) {
	controller := device.WiFiConfig.Controller
	switch {
	case controller == "":
	case controller == device.Name:
		v.addError(prefix+".controller", i18n.FoundWiFiControllerSelf, nil)
	case !knownNames[controller]:
		v.addError(prefix+".controller", i18n.FoundWiFiControllerUnknown, apierr.Values{"controller": controller})
	}
}

func (v *Validator) validateWiFiRadio(
	radio *WiFiRadio,
	prefix string,
	radioInterfaces map[string]bool,
	claimed map[string]int,
) {
	v.validateWiFiRadioInterface(radio, prefix, radioInterfaces, claimed)

	if ssid := len(radio.SSID); ssid == 0 || ssid > maxSSIDOctets {
		v.addError(prefix+".ssid", i18n.FoundSSIDLength, apierr.Values{"limit": maxSSIDOctets, "octets": ssid})
	}

	if address, err := net.ParseMAC(radio.BSSID); err != nil {
		v.addError(prefix+".bssid", i18n.FoundBSSIDInvalid, apierr.Values{"bssid": radio.BSSID})
	} else if address[0]&1 == 1 {
		v.addError(prefix+".bssid", i18n.FoundBSSIDGroupAddress, apierr.Values{"bssid": radio.BSSID})
	}

	v.validateWiFiRadioChannel(radio, prefix)

	if radio.TxPowerDBM < devicestate.MinRadioTxPowerDBM || radio.TxPowerDBM > devicestate.MaxRadioTxPowerDBM {
		v.addError(prefix+".tx_power_dbm", i18n.FoundWiFiPowerOutOfRange,
			apierr.Values{
				"min": devicestate.MinRadioTxPowerDBM, "max": devicestate.MaxRadioTxPowerDBM, "power": radio.TxPowerDBM,
			})
	}

	for index := range radio.Clients {
		v.validateWiFiClient(&radio.Clients[index], fmt.Sprintf("%s.clients[%d]", prefix, index))
	}
}

func (v *Validator) validateWiFiClient(client *WiFiClient, prefix string) {
	v.validateWiFiClientAddress(client, prefix)

	if client.AssociatedSeconds < 1 {
		v.addError(prefix+".associated_seconds", i18n.FoundStationAssociationTooShort,
			apierr.Values{"seconds": client.AssociatedSeconds})
	}

	if client.SignalDBM < minClientSignalDBM || client.SignalDBM > maxClientSignalDBM {
		v.addError(prefix+".signal_dbm", i18n.FoundStationSignalOutOfRange,
			apierr.Values{"min": minClientSignalDBM, "max": maxClientSignalDBM, "signal": client.SignalDBM})
	}

	if client.SignalQualityPct < 1 || client.SignalQualityPct > maxSignalQualityPct {
		v.addError(prefix+".signal_quality_pct", i18n.FoundStationQualityOutOfRange,
			apierr.Values{"limit": maxSignalQualityPct, "percent": client.SignalQualityPct})
	}
}

func (v *Validator) validateWiFiClientAddress(client *WiFiClient, prefix string) {
	address, err := net.ParseMAC(client.MAC)
	switch {
	case err != nil:
		v.addError(prefix+".mac", i18n.FoundStationMACInvalid, apierr.Values{"mac": client.MAC})
	case address[0]&1 == 1:
		v.addError(prefix+".mac", i18n.FoundStationMACGroupAddress, apierr.Values{"mac": client.MAC})
	}

	if ip := net.ParseIP(client.IPAddress); ip == nil || ip.To4() == nil {
		v.addError(prefix+".ip_address", i18n.FoundStationAddressNotIPv4,
			apierr.Values{"address": client.IPAddress})
	}
}

func (v *Validator) validateWiFiRadioInterface(
	radio *WiFiRadio,
	prefix string,
	radioInterfaces map[string]bool,
	claimed map[string]int,
) {
	isRadio, exists := radioInterfaces[radio.Interface]
	switch {
	case !exists:
		v.addError(prefix+".interface", i18n.FoundRadioInterfaceMissing,
			apierr.Values{"interface": radio.Interface})
	case !isRadio:
		v.addError(prefix+".interface", i18n.FoundRadioInterfaceNotWiFi,
			apierr.Values{"interface": radio.Interface, "type": wifiRadioInterfaceType})
	default:
		if first, taken := claimed[radio.Interface]; taken {
			v.addError(prefix+".interface", i18n.FoundRadioInterfaceTaken,
				apierr.Values{"interface": radio.Interface, "index": first})
		}
	}
	if _, taken := claimed[radio.Interface]; !taken {
		claimed[radio.Interface] = len(claimed)
	}
}

func (v *Validator) validateWiFiRadioChannel(radio *WiFiRadio, prefix string) {
	limits, known := wifiChannelRange(radio.Band)
	if !known {
		v.addError(prefix+".band", i18n.FoundRadioBandUnknown,
			apierr.Values{"bands": strings.Join(WiFiBands(), ", "), "band": radio.Band})

		return
	}
	if radio.Channel < limits.first || radio.Channel > limits.last {
		v.addError(prefix+".channel", i18n.FoundRadioChannelOutOfRange,
			apierr.Values{"channel": radio.Channel, "band": radio.Band, "first": limits.first, "last": limits.last})
	}
}

// validateWiFiBSSIDs reports a BSSID authored on more than one radio. The BSSID
// is what a wireless tester uses to tell two radios apart -- it is the address
// in every frame they send -- so the same one twice makes one of them
// unreportable rather than merely duplicated.
func (v *Validator) validateWiFiBSSIDs(cfg *Config) {
	owners := make(map[string]string)
	for _, segment := range cfg.NormalizedSegments() {
		for index := range segment.Devices {
			device := &segment.Devices[index]
			if device.WiFiConfig == nil {
				continue
			}
			for radio := range device.WiFiConfig.Radios {
				v.claimBSSID(device, radio, owners)
			}
		}
	}
}

func (v *Validator) claimBSSID(device *Device, radio int, owners map[string]string) {
	authored := device.WiFiConfig.Radios[radio].BSSID
	address, err := net.ParseMAC(authored)
	if err != nil {
		return
	}
	key := address.String()
	field := fmt.Sprintf("%s.wifi.radios[%d].bssid", device.Name, radio)
	if owner, taken := owners[key]; taken {
		v.addError(field, i18n.FoundBSSIDTwice, apierr.Values{"bssid": key, "device": owner})

		return
	}
	owners[key] = device.Name
}

// validateWiFiStations reports a station authored on more than one radio,
// anywhere in the scenario. A station is associated to one radio at a time;
// moving it is what a roam does, so authoring it twice would leave a roam
// unable to say which of the two it moved.
func (v *Validator) validateWiFiStations(cfg *Config) {
	owners := make(map[string]string)
	for _, segment := range cfg.NormalizedSegments() {
		for index := range segment.Devices {
			device := &segment.Devices[index]
			if device.WiFiConfig == nil {
				continue
			}
			for radio := range device.WiFiConfig.Radios {
				v.claimStations(device, radio, owners)
			}
		}
	}
}

func (v *Validator) claimStations(device *Device, radio int, owners map[string]string) {
	for index, client := range device.WiFiConfig.Radios[radio].Clients {
		address, err := net.ParseMAC(client.MAC)
		if err != nil {
			continue
		}
		key := address.String()
		field := fmt.Sprintf("%s.wifi.radios[%d].clients[%d]", device.Name, radio, index)
		if owner, taken := owners[key]; taken {
			v.addError(field+".mac", i18n.FoundStationTwice, apierr.Values{"mac": key, "place": owner})

			continue
		}
		owners[key] = field
	}
}

// radioInterfacesByName maps every interface of the device to whether it is a
// radio, so an interface that is missing and one that is the wrong type get
// different errors.
func radioInterfacesByName(device *Device) map[string]bool {
	interfaces := make(map[string]bool, len(device.Interfaces))
	for _, iface := range device.Interfaces {
		interfaces[iface.Name] = strings.EqualFold(iface.Type, wifiRadioInterfaceType)
	}

	return interfaces
}
