package scenario

import "github.com/MustardSeedNetworks/niac-go/internal/converter"

// packServices names the ports a pack device opens beyond those with a block
// of their own, by its catalog role or, for a server, by what it serves. A
// port is listed only where a source shows it on the real product:
//
//   - the ESXi host's client: the recorded vmware-esxi-01 walk listens on 443;
//   - ONTAP's management and the Catalyst 9800's web interface: NetApp's and
//     Cisco's port tables name TCP 443;
//   - the camera: the AXIS OS hardening guide lists HTTPS on 443, and 554 is
//     its default RTSP port;
//   - HP's LaserJets serve IPP on 631, and Zebra's IPP/IPPS Configuration Guide
//     (P1140936-01EN) has it on by default from Link-OS 7.4; Epson's TM-T88VII
//     manual lists LPR and the raw port alone;
//   - SMB is what makes a file server one, and OPC UA has TCP 4840 with IANA.
func packServices(role string) []string {
	switch role {
	case "hypervisor", "storage-array", "controller":
		return []string{converter.ServiceHTTPS}
	case "ip-camera":
		return []string{converter.ServiceHTTPS, converter.ServiceRTSP}
	case "FILE":
		return []string{converter.ServiceSMB}
	case "OPC":
		return []string{converter.ServiceOPCUA}
	case "office-printer", "label-printer", "barcode-printer":
		return []string{converter.ServiceIPP}
	default:
		return nil
	}
}

// packHTTP serves the camera's web interface, whose port 80 AXIS OS 11 opens
// and to which its WS-Discovery answer points.
func packHTTP(role string) *converter.HTTPConfig {
	if role != "ip-camera" {
		return nil
	}
	return &converter.HTTPConfig{Enabled: true}
}
