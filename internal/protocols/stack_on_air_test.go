package protocols

import (
	"testing"

	"github.com/gosnmp/gosnmp"

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
)

// A real client shows in both tables an NMS reads, the access point's own and
// its controller's, although its IP address is not known yet, and is gone from
// both when it leaves.
func TestARealClientIsServedOverSNMP(t *testing.T) {
	const (
		device = "MED-AP-02"
		mac    = "02:00:00:00:00:07"
		// cDot11ClientIpAddressType and cDot11ClientIpAddress of ifIndex 1,
		// "corp-wifi" and mac.
		index       = ".1.9.99.111.114.112.45.119.105.102.105.2.0.0.0.0.7"
		addressType = "1.3.6.1.4.1.9.9.273.1.2.1.1.15" + index
		address     = "1.3.6.1.4.1.9.9.273.1.2.1.1.16" + index
		// bsnMobileStationIPAddress of mac.
		controllerAddress = "1.3.6.1.4.1.14179.2.1.4.1.2.2.0.0.0.0.7"
	)
	stack, cfg := roamTestStack(t)
	accessPoint, controller := stack.snmpAgents[&cfg.Devices[2]].baseAgent, stack.snmpAgents[&cfg.Devices[0]].baseAgent

	if err := stack.StationJoined(
		device,
		devicestate.Station{MAC: mac, Radio: "Dot11Radio0", SignalDBM: -48},
	); err != nil {
		t.Fatal(err)
	}
	if value, err := accessPoint.HandleGet(addressType); err != nil || value.Value != 0 {
		t.Errorf("address type = %+v, %v, want unknown", value, err)
	}
	for oid, get := range map[string]func(string) (any, gosnmp.Asn1BER, error){
		address: func(oid string) (any, gosnmp.Asn1BER, error) {
			value, err := accessPoint.HandleGet(oid)
			return value.Value, value.Type, err
		},
		controllerAddress: func(oid string) (any, gosnmp.Asn1BER, error) {
			value, err := controller.HandleGet(oid)
			return value.Value, value.Type, err
		},
	} {
		value, kind, err := get(oid)
		if err != nil {
			t.Fatalf("GET %s: %v", oid, err)
		}
		packet := &gosnmp.SnmpPacket{
			Version: gosnmp.Version2c, Community: "test", PDUType: gosnmp.GetResponse,
			Variables: []gosnmp.SnmpPDU{{Name: oid, Type: kind, Value: value}},
		}
		if _, err = packet.MarshalMsg(); err != nil {
			t.Errorf("%s = %v does not go out: %v", oid, value, err)
		}
	}

	if err := stack.StationLeft(device, mac, devicestate.EventStationLeft); err != nil {
		t.Fatal(err)
	}
	if value, err := accessPoint.HandleGet(address); err == nil && value.Type != gosnmp.NoSuchInstance {
		t.Errorf("the access point still serves %+v", value)
	}
	if value, err := controller.HandleGet(controllerAddress); err == nil && value.Type != gosnmp.NoSuchInstance {
		t.Errorf("the controller still serves %+v", value)
	}
}
