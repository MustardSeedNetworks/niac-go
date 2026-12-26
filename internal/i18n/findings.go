// SPDX-License-Identifier: BUSL-1.1

package i18n

import (
	"embed"
	"encoding/json"
	"errors"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
)

// Finding names one thing that is wrong with what a person sent. Refusals list
// them. Every one has its text in each findings.json, which follows the field at
// fault or, without a field, stands alone.
type Finding string

// The findings a person can meet. The page also has texts for
// [apierr.TextMoreFindings], one for one and one for several.
const (
	FoundAboveMaximum               Finding = "above_maximum"
	FoundAddressNotUnicastIPv4      Finding = "address_not_unicast_ipv4"
	FoundBSSIDGroupAddress          Finding = "bssid_group_address"
	FoundBSSIDInvalid               Finding = "bssid_invalid"
	FoundBSSIDTwice                 Finding = "bssid_twice"
	FoundBundleDamaged              Finding = "bundle_damaged"
	FoundBundleEntryOutside         Finding = "bundle_entry_outside"
	FoundBundleEntryTooLarge        Finding = "bundle_entry_too_large"
	FoundBundleEntryUnknown         Finding = "bundle_entry_unknown"
	FoundBundleEntryUnsupported     Finding = "bundle_entry_unsupported"
	FoundBundleNotGzip              Finding = "bundle_not_gzip"
	FoundBundleTooLarge             Finding = "bundle_too_large"
	FoundDHCPPoolInvalid            Finding = "dhcp_pool_invalid"
	FoundDHCPRelayNeedsNetworks     Finding = "dhcp_relay_needs_networks"
	FoundDHCPScopesNeedNetworks     Finding = "dhcp_scopes_need_networks"
	FoundDHCPv6Lifetimes            Finding = "dhcpv6_lifetimes"
	FoundDHCPv6PoolNetwork          Finding = "dhcpv6_pool_network"
	FoundDHCPv6PoolRange            Finding = "dhcpv6_pool_range"
	FoundDHCPv6PoolScope            Finding = "dhcpv6_pool_scope"
	FoundDHCPv6Settings             Finding = "dhcpv6_settings"
	FoundDNSAddressRequired         Finding = "dns_address_required"
	FoundDNSForwarderSelf           Finding = "dns_forwarder_self"
	FoundDNSNameRequired            Finding = "dns_name_required"
	FoundDNSRCodeOutOfRange         Finding = "dns_rcode_out_of_range"
	FoundDeviceNameRequired         Finding = "device_name_required"
	FoundDeviceNameTwice            Finding = "device_name_twice"
	FoundDeviceTypeRequired         Finding = "device_type_required"
	FoundDomainNameInvalid          Finding = "domain_name_invalid"
	FoundDot1XPortTwice             Finding = "dot1x_port_twice"
	FoundDot1XPortUnknown           Finding = "dot1x_port_unknown"
	FoundDot1XPortsMissing          Finding = "dot1x_ports_missing"
	FoundDot1XSecretMissing         Finding = "dot1x_secret_missing"
	FoundDot1XServerMissing         Finding = "dot1x_server_missing"
	FoundDraftDeviceExists          Finding = "draft_device_exists"
	FoundDraftDeviceMissing         Finding = "draft_device_missing"
	FoundDraftDeviceNameMissing     Finding = "draft_device_name_missing"
	FoundDraftInterfaceMissing      Finding = "draft_interface_missing"
	FoundDraftInterfaceNotPhysical  Finding = "draft_interface_not_physical"
	FoundDraftInterfaceTaken        Finding = "draft_interface_taken"
	FoundDraftLinkAcrossSegments    Finding = "draft_link_across_segments"
	FoundDraftLinkMissing           Finding = "draft_link_missing"
	FoundDraftLinkOneDevice         Finding = "draft_link_one_device"
	FoundDraftLinkSidesDiffer       Finding = "draft_link_sides_differ"
	FoundDraftNativeVLANMissing     Finding = "draft_native_vlan_missing"
	FoundDraftProfilesUnreadable    Finding = "draft_profiles_unreadable"
	FoundDraftSegmentFromFile       Finding = "draft_segment_from_file"
	FoundDraftSegmented             Finding = "draft_segmented"
	FoundDraftWalkElsewhere         Finding = "draft_walk_elsewhere"
	FoundDraftWalkMissing           Finding = "draft_walk_missing"
	FoundDraftYAMLUnreadable        Finding = "draft_yaml_unreadable"
	FoundEtherNetIPNameInvalid      Finding = "ethernetip_name_invalid"
	FoundFlowCollectorAddress       Finding = "flow_collector_address"
	FoundFlowCollectorEmpty         Finding = "flow_collector_empty"
	FoundFlowCollectorInvalid       Finding = "flow_collector_invalid"
	FoundFlowCollectorPort          Finding = "flow_collector_port"
	FoundFlowCollectorsMissing      Finding = "flow_collectors_missing"
	FoundFlowCollectorsTooMany      Finding = "flow_collectors_too_many"
	FoundFlowFormatUnknown          Finding = "flow_format_unknown"
	FoundFlowNeedsSNMP              Finding = "flow_needs_snmp"
	FoundFlowRateOutOfRange         Finding = "flow_rate_out_of_range"
	FoundFlowRateWithSFlow          Finding = "flow_rate_with_sflow"
	FoundFlowSamplingOutOfRange     Finding = "flow_sampling_out_of_range"
	FoundFlowSamplingWithoutSFlow   Finding = "flow_sampling_without_sflow"
	FoundIPMissing                  Finding = "ip_missing"
	FoundIPTwice                    Finding = "ip_twice"
	FoundInterfaceNameCharacters    Finding = "interface_name_characters"
	FoundInterfaceNameNotNpcap      Finding = "interface_name_not_npcap"
	FoundInterfaceNameStart         Finding = "interface_name_start"
	FoundMACInvalid                 Finding = "mac_invalid"
	FoundMACTwice                   Finding = "mac_twice"
	FoundMIBOIDInvalid              Finding = "mib_oid_invalid"
	FoundMIBOIDTwice                Finding = "mib_oid_twice"
	FoundMIBTypeMissing             Finding = "mib_type_missing"
	FoundModbusRegistersOutOfRange  Finding = "modbus_registers_out_of_range"
	FoundNativeVLANOutOfRange       Finding = "native_vlan_out_of_range"
	FoundNegative                   Finding = "negative"
	FoundNetBIOSNameRequired        Finding = "netbios_name_required"
	FoundNetBIOSNameTooLong         Finding = "netbios_name_too_long"
	FoundNotAboveZero               Finding = "not_above_zero"
	FoundNotDomainName              Finding = "not_domain_name"
	FoundNotIPv4                    Finding = "not_ipv4"
	FoundNotIPv6                    Finding = "not_ipv6"
	FoundONVIFHardwareInvalid       Finding = "onvif_hardware_invalid"
	FoundONVIFNameInvalid           Finding = "onvif_name_invalid"
	FoundOutOfRange                 Finding = "out_of_range"
	FoundPJLIDInvalid               Finding = "pjl_id_invalid"
	FoundPathWithParent             Finding = "path_with_parent"
	FoundPcapByteOrderUnknown       Finding = "pcap_byte_order_unknown"
	FoundPcapFormatUnknown          Finding = "pcap_format_unknown"
	FoundPcapHeaderIncomplete       Finding = "pcap_header_incomplete"
	FoundPcapLinkTypeUnknown        Finding = "pcap_link_type_unknown"
	FoundPcapVersionUnsupported     Finding = "pcap_version_unsupported"
	FoundPoEBudgetExceeded          Finding = "poe_budget_exceeded"
	FoundPoEBudgetOutOfRange        Finding = "poe_budget_out_of_range"
	FoundPoEThresholdOutOfRange     Finding = "poe_threshold_out_of_range"
	FoundPortChannelIDNotPositive   Finding = "port_channel_id_not_positive"
	FoundPortChannelIDTwice         Finding = "port_channel_id_twice"
	FoundPortChannelMemberEmpty     Finding = "port_channel_member_empty"
	FoundPortChannelMemberTaken     Finding = "port_channel_member_taken"
	FoundPortChannelMembersMissing  Finding = "port_channel_members_missing"
	FoundProfileInterfaceInvalid    Finding = "profile_interface_invalid"
	FoundProfileRoleCharacters      Finding = "profile_role_characters"
	FoundProfileSoftwareTooLong     Finding = "profile_software_too_long"
	FoundProfileTextLength          Finding = "profile_text_length"
	FoundProfileTooManyInterfaces   Finding = "profile_too_many_interfaces"
	FoundProfileTypeUnknown         Finding = "profile_type_unknown"
	FoundRADIUSClientAddressMissing Finding = "radius_client_address_missing"
	FoundRADIUSClientSecretMissing  Finding = "radius_client_secret_missing"
	FoundRADIUSClientTwice          Finding = "radius_client_twice"
	FoundRADIUSClientsMissing       Finding = "radius_clients_missing"
	FoundRADIUSLoginLength          Finding = "radius_login_length"
	FoundRADIUSUsernameLength       Finding = "radius_username_length"
	FoundRADIUSUsernameTwice        Finding = "radius_username_twice"
	FoundRadioBandUnknown           Finding = "radio_band_unknown"
	FoundRadioChannelOutOfRange     Finding = "radio_channel_out_of_range"
	FoundRadioInterfaceMissing      Finding = "radio_interface_missing"
	FoundRadioInterfaceNotWiFi      Finding = "radio_interface_not_wifi"
	FoundRadioInterfaceTaken        Finding = "radio_interface_taken"
	FoundRequired                   Finding = "required"
	FoundReverseDNSAddressRequired  Finding = "reverse_dns_address_required"
	FoundReverseDNSNameRequired     Finding = "reverse_dns_name_required"
	FoundSIPUserAgentInvalid        Finding = "sip_user_agent_invalid"
	FoundSNMPAccessAddressMissing   Finding = "snmp_access_address_missing"
	FoundSNMPCommunityMissing       Finding = "snmp_community_missing"
	FoundSSHBannerInvalid           Finding = "ssh_banner_invalid"
	FoundSSHEnvMissing              Finding = "ssh_env_missing"
	FoundSSHEnvNotAllowed           Finding = "ssh_env_not_allowed"
	FoundSSHEnvOfDaemon             Finding = "ssh_env_of_daemon"
	FoundSSHUsernameMissing         Finding = "ssh_username_missing"
	FoundSSIDLength                 Finding = "ssid_length"
	FoundSegmentTagTwice            Finding = "segment_tag_twice"
	FoundSessionIDCharacters        Finding = "session_id_characters"
	FoundSnoopHeaderIncomplete      Finding = "snoop_header_incomplete"
	FoundSnoopPacketDamaged         Finding = "snoop_packet_damaged"
	FoundSnoopVersionUnsupported    Finding = "snoop_version_unsupported"
	FoundStationAddressNotIPv4      Finding = "station_address_not_ipv4"
	FoundStationAssociationTooShort Finding = "station_association_too_short"
	FoundStationMACGroupAddress     Finding = "station_mac_group_address"
	FoundStationMACInvalid          Finding = "station_mac_invalid"
	FoundStationQualityOutOfRange   Finding = "station_quality_out_of_range"
	FoundStationSignalOutOfRange    Finding = "station_signal_out_of_range"
	FoundStationTwice               Finding = "station_twice"
	FoundSubnetMaskInvalid          Finding = "subnet_mask_invalid"
	FoundSyslogReceiverEmpty        Finding = "syslog_receiver_empty"
	FoundSyslogReceiverInvalid      Finding = "syslog_receiver_invalid"
	FoundSyslogReceiverPort         Finding = "syslog_receiver_port"
	FoundSyslogReceiversMissing     Finding = "syslog_receivers_missing"
	FoundTTLAddressNotIPv4          Finding = "ttl_address_not_ipv4"
	FoundTTLMaskNotIPv4             Finding = "ttl_mask_not_ipv4"
	FoundTTLOutOfRange              Finding = "ttl_out_of_range"
	FoundTooLarge                   Finding = "too_large"
	FoundTooLong                    Finding = "too_long"
	FoundTrapReceiverAddress        Finding = "trap_receiver_address"
	FoundTrapReceiverEmpty          Finding = "trap_receiver_empty"
	FoundTrapReceiverInvalid        Finding = "trap_receiver_invalid"
	FoundTrapReceiverPort           Finding = "trap_receiver_port"
	FoundTrunkInterfaceRequired     Finding = "trunk_interface_required"
	FoundTrunkInterfaceTwice        Finding = "trunk_interface_twice"
	FoundVLANOutOfRange             Finding = "vlan_out_of_range"
	FoundWalkAuthenticationShort    Finding = "walk_authentication_short"
	FoundWalkCommunityLength        Finding = "walk_community_length"
	FoundWalkEntryLimit             Finding = "walk_entry_limit"
	FoundWalkExtensionUnknown       Finding = "walk_extension_unknown"
	FoundWalkFileMissing            Finding = "walk_file_missing"
	FoundWalkFileNotRegular         Finding = "walk_file_not_regular"
	FoundWalkFolderOutside          Finding = "walk_folder_outside"
	FoundWalkNoAnswer               Finding = "walk_no_answer"
	FoundWalkPrivacyIncomplete      Finding = "walk_privacy_incomplete"
	FoundWalkSizeLimit              Finding = "walk_size_limit"
	FoundWalkTargetNotAddress       Finding = "walk_target_not_address"
	FoundWalkTargetUnreachable      Finding = "walk_target_unreachable"
	FoundWalkTimeoutOutOfRange      Finding = "walk_timeout_out_of_range"
	FoundWalkUsernameLength         Finding = "walk_username_length"
	FoundWebhookAddressLinkLocal    Finding = "webhook_address_link_local"
	FoundWebhookAddressLoopback     Finding = "webhook_address_loopback"
	FoundWebhookAddressPrivate      Finding = "webhook_address_private"
	FoundWebhookAddressUnspecified  Finding = "webhook_address_unspecified"
	FoundWebhookHostBlocked         Finding = "webhook_host_blocked"
	FoundWebhookHostMissing         Finding = "webhook_host_missing"
	FoundWebhookScheme              Finding = "webhook_scheme"
	FoundWebhookURLInvalid          Finding = "webhook_url_invalid"
	FoundWiFiControllerSelf         Finding = "wifi_controller_self"
	FoundWiFiControllerUnknown      Finding = "wifi_controller_unknown"
	FoundWiFiPowerOutOfRange        Finding = "wifi_power_out_of_range"
	FoundWiFiRadiosMissing          Finding = "wifi_radios_missing"
)

//go:embed locales/en/findings.json
var findingFile embed.FS

// say is f in English, with values.
func (f Finding) say(values apierr.Values) string {
	data, err := findingFile.ReadFile("locales/en/findings.json")
	if err != nil {
		panic(err) // embedded above
	}
	var texts map[Finding]string
	if err = json.Unmarshal(data, &texts); err != nil {
		panic(err) // a test reads the same file
	}
	return fill(texts[f], values)
}

// At is f about field, or about the whole request when field is empty.
func (f Finding) At(field string, values apierr.Values) apierr.Detail {
	return apierr.Detail{Field: field, Reason: f.say(values), Text: &apierr.Text{Code: string(f), Values: values}}
}

// Err is f as an error of the kind that a caller looks for with errors.Is. It says
// only what f says.
func (f Finding) Err(kind error, values apierr.Values) error {
	return &foundError{finding: f, kind: kind, values: values}
}

type foundError struct {
	finding Finding
	kind    error
	values  apierr.Values
}

func (e *foundError) Error() string { return e.finding.say(e.values) }

func (e *foundError) Unwrap() error { return e.kind }

// FindingOf is the finding that err was made of by [Finding.Err], about field. It
// reports false for any other error.
func FindingOf(err error, field string) (apierr.Detail, bool) {
	found, ok := errors.AsType[*foundError](err)
	if !ok {
		return apierr.Detail{}, false
	}
	return found.finding.At(field, found.values), true
}
