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
	FoundAboveMaximum              Finding = "above_maximum"
	FoundAddressNotUnicastIPv4     Finding = "address_not_unicast_ipv4"
	FoundBundleDamaged             Finding = "bundle_damaged"
	FoundBundleEntryOutside        Finding = "bundle_entry_outside"
	FoundBundleEntryTooLarge       Finding = "bundle_entry_too_large"
	FoundBundleEntryUnknown        Finding = "bundle_entry_unknown"
	FoundBundleEntryUnsupported    Finding = "bundle_entry_unsupported"
	FoundBundleNotGzip             Finding = "bundle_not_gzip"
	FoundBundleTooLarge            Finding = "bundle_too_large"
	FoundDraftDeviceExists         Finding = "draft_device_exists"
	FoundDraftDeviceMissing        Finding = "draft_device_missing"
	FoundDraftDeviceNameMissing    Finding = "draft_device_name_missing"
	FoundDraftInterfaceMissing     Finding = "draft_interface_missing"
	FoundDraftInterfaceNotPhysical Finding = "draft_interface_not_physical"
	FoundDraftInterfaceTaken       Finding = "draft_interface_taken"
	FoundDraftLinkAcrossSegments   Finding = "draft_link_across_segments"
	FoundDraftLinkMissing          Finding = "draft_link_missing"
	FoundDraftLinkOneDevice        Finding = "draft_link_one_device"
	FoundDraftLinkSidesDiffer      Finding = "draft_link_sides_differ"
	FoundDraftNativeVLANMissing    Finding = "draft_native_vlan_missing"
	FoundDraftProfilesUnreadable   Finding = "draft_profiles_unreadable"
	FoundDraftSegmentFromFile      Finding = "draft_segment_from_file"
	FoundDraftSegmented            Finding = "draft_segmented"
	FoundDraftWalkElsewhere        Finding = "draft_walk_elsewhere"
	FoundDraftWalkMissing          Finding = "draft_walk_missing"
	FoundDraftYAMLUnreadable       Finding = "draft_yaml_unreadable"
	FoundInterfaceNameCharacters   Finding = "interface_name_characters"
	FoundInterfaceNameNotNpcap     Finding = "interface_name_not_npcap"
	FoundInterfaceNameStart        Finding = "interface_name_start"
	FoundNegative                  Finding = "negative"
	FoundNotAboveZero              Finding = "not_above_zero"
	FoundOutOfRange                Finding = "out_of_range"
	FoundPathWithParent            Finding = "path_with_parent"
	FoundPcapByteOrderUnknown      Finding = "pcap_byte_order_unknown"
	FoundPcapFormatUnknown         Finding = "pcap_format_unknown"
	FoundPcapHeaderIncomplete      Finding = "pcap_header_incomplete"
	FoundPcapLinkTypeUnknown       Finding = "pcap_link_type_unknown"
	FoundPcapVersionUnsupported    Finding = "pcap_version_unsupported"
	FoundProfileInterfaceInvalid   Finding = "profile_interface_invalid"
	FoundProfileRoleCharacters     Finding = "profile_role_characters"
	FoundProfileSoftwareTooLong    Finding = "profile_software_too_long"
	FoundProfileTextLength         Finding = "profile_text_length"
	FoundProfileTooManyInterfaces  Finding = "profile_too_many_interfaces"
	FoundProfileTypeUnknown        Finding = "profile_type_unknown"
	FoundRequired                  Finding = "required"
	FoundSessionIDCharacters       Finding = "session_id_characters"
	FoundSnoopHeaderIncomplete     Finding = "snoop_header_incomplete"
	FoundSnoopPacketDamaged        Finding = "snoop_packet_damaged"
	FoundSnoopVersionUnsupported   Finding = "snoop_version_unsupported"
	FoundTooLarge                  Finding = "too_large"
	FoundTooLong                   Finding = "too_long"
	FoundWalkAuthenticationShort   Finding = "walk_authentication_short"
	FoundWalkCommunityLength       Finding = "walk_community_length"
	FoundWalkEntryLimit            Finding = "walk_entry_limit"
	FoundWalkExtensionUnknown      Finding = "walk_extension_unknown"
	FoundWalkFileMissing           Finding = "walk_file_missing"
	FoundWalkFileNotRegular        Finding = "walk_file_not_regular"
	FoundWalkFolderOutside         Finding = "walk_folder_outside"
	FoundWalkNoAnswer              Finding = "walk_no_answer"
	FoundWalkPrivacyIncomplete     Finding = "walk_privacy_incomplete"
	FoundWalkSizeLimit             Finding = "walk_size_limit"
	FoundWalkTargetNotAddress      Finding = "walk_target_not_address"
	FoundWalkTargetUnreachable     Finding = "walk_target_unreachable"
	FoundWalkTimeoutOutOfRange     Finding = "walk_timeout_out_of_range"
	FoundWalkUsernameLength        Finding = "walk_username_length"
	FoundWebhookAddressLinkLocal   Finding = "webhook_address_link_local"
	FoundWebhookAddressLoopback    Finding = "webhook_address_loopback"
	FoundWebhookAddressPrivate     Finding = "webhook_address_private"
	FoundWebhookAddressUnspecified Finding = "webhook_address_unspecified"
	FoundWebhookHostBlocked        Finding = "webhook_host_blocked"
	FoundWebhookHostMissing        Finding = "webhook_host_missing"
	FoundWebhookScheme             Finding = "webhook_scheme"
	FoundWebhookURLInvalid         Finding = "webhook_url_invalid"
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
