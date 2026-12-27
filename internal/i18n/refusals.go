// SPDX-License-Identifier: BUSL-1.1

// Package i18n holds what the daemon says in more than one language. The page
// reads the same files.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
)

// Refusal names why the daemon refuses a request that a person can make. Every
// one has its text in each refusals.json. The answer carries the code and its
// values beside the English text, and the page words it in its own language.
type Refusal string

// The refusals a person can meet. One without a hint is a fault of the daemon
// itself, made by Fault, and has the hint of RefusedDaemonFault.
const (
	RefusedAccountUnreadable              Refusal = "account_unreadable"
	RefusedAlertPolicyInvalid             Refusal = "alert_policy_invalid"
	RefusedAlertPolicyNotSaved            Refusal = "alert_policy_not_saved"
	RefusedAlertPolicyStale               Refusal = "alert_policy_stale"
	RefusedAlertPolicyUnreadable          Refusal = "alert_policy_unreadable"
	RefusedBackupInvalid                  Refusal = "backup_invalid"
	RefusedBackupLater                    Refusal = "backup_later"
	RefusedBundleMissing                  Refusal = "bundle_missing"
	RefusedBundleNeedsDaemon              Refusal = "bundle_needs_daemon"
	RefusedBundleNotInstalled             Refusal = "bundle_not_installed"
	RefusedBundleRefused                  Refusal = "bundle_refused"
	RefusedCaptureFilterInvalid           Refusal = "capture_filter_invalid"
	RefusedCaptureFilterNotCleared        Refusal = "capture_filter_not_cleared"
	RefusedCapturedWalkNotRead            Refusal = "captured_walk_not_read"
	RefusedCapturedWalkUnavailable        Refusal = "captured_walk_unavailable"
	RefusedCapturedWalkWithoutProfileData Refusal = "captured_walk_without_profile_data"
	RefusedConfigNotLoaded                Refusal = "config_not_loaded"
	RefusedConfigurationStale             Refusal = "configuration_stale"
	RefusedDaemonFault                    Refusal = "daemon_fault"
	RefusedDeviceActionNoEffect           Refusal = "device_action_no_effect"
	RefusedDeviceActionNotStarted         Refusal = "device_action_not_started"
	RefusedDeviceActionUnknown            Refusal = "device_action_unknown"
	RefusedDeviceNotInScenario            Refusal = "device_not_in_scenario"
	RefusedDeviceNotInSimulation          Refusal = "device_not_in_simulation"
	RefusedDeviceStale                    Refusal = "device_stale"
	RefusedDiskFull                       Refusal = "disk_full"
	RefusedDraftEmpty                     Refusal = "draft_empty"
	RefusedDraftFaultInvalid              Refusal = "draft_fault_invalid"
	RefusedDraftMissing                   Refusal = "draft_missing"
	RefusedDraftNameInvalid               Refusal = "draft_name_invalid"
	RefusedDraftNameTaken                 Refusal = "draft_name_taken"
	RefusedDraftNotCreated                Refusal = "draft_not_created"
	RefusedDraftNotDeleted                Refusal = "draft_not_deleted"
	RefusedDraftNotLoadable               Refusal = "draft_not_loadable"
	RefusedDraftNotRead                   Refusal = "draft_not_read"
	RefusedDraftNotSaved                  Refusal = "draft_not_saved"
	RefusedDraftNotWritten                Refusal = "draft_not_written"
	RefusedDraftProfileUnusable           Refusal = "draft_profile_unusable"
	RefusedDraftStale                     Refusal = "draft_stale"
	RefusedDraftTooLarge                  Refusal = "draft_too_large"
	RefusedDraftTopologyConflict          Refusal = "draft_topology_conflict"
	RefusedDraftTopologyInvalid           Refusal = "draft_topology_invalid"
	RefusedDraftTopologyMissing           Refusal = "draft_topology_missing"
	RefusedDraftTopologyNotApplied        Refusal = "draft_topology_not_applied"
	RefusedDraftsNotListed                Refusal = "drafts_not_listed"
	RefusedExampleMissing                 Refusal = "example_missing"
	RefusedExampleNotCopied               Refusal = "example_not_copied"
	RefusedExampleReadOnly                Refusal = "example_read_only"
	RefusedFaultAddressInvalid            Refusal = "fault_address_invalid"
	RefusedFaultAddressWithoutPeer        Refusal = "fault_address_without_peer"
	RefusedFaultDeviceAmbiguous           Refusal = "fault_device_ambiguous"
	RefusedFaultDeviceMissing             Refusal = "fault_device_missing"
	RefusedFaultInterfaceMissing          Refusal = "fault_interface_missing"
	RefusedFaultNotApplied                Refusal = "fault_not_applied"
	RefusedFaultPortWithoutPoE            Refusal = "fault_port_without_poe"
	RefusedFaultRequestInvalid            Refusal = "fault_request_invalid"
	RefusedFaultServiceAbsent             Refusal = "fault_service_absent"
	RefusedFaultTypeUnknown               Refusal = "fault_type_unknown"
	RefusedFaultUnobservable              Refusal = "fault_unobservable"
	RefusedFaultValueOutOfRange           Refusal = "fault_value_out_of_range"
	RefusedFilesNotListed                 Refusal = "files_not_listed"
	RefusedForgetUnsaved                  Refusal = "forget_unsaved"
	RefusedGeneratedWalkNotAttached       Refusal = "generated_walk_not_attached"
	RefusedGeneratedWalkNotSaved          Refusal = "generated_walk_not_saved"
	RefusedLibraryBackupNotWritten        Refusal = "library_backup_not_written"
	RefusedLibraryEmpty                   Refusal = "library_empty"
	RefusedLibraryNameInvalid             Refusal = "library_name_invalid"
	RefusedLibraryNotArchived             Refusal = "library_not_archived"
	RefusedLibraryNotRestored             Refusal = "library_not_restored"
	RefusedLibraryUnavailable             Refusal = "library_unavailable"
	RefusedLiveUpdatesOff                 Refusal = "live_updates_off"
	RefusedLiveUpdatesUnavailable         Refusal = "live_updates_unavailable"
	RefusedNetworkEmpty                   Refusal = "network_empty"
	RefusedNetworkInvalid                 Refusal = "network_invalid"
	RefusedNetworkMissing                 Refusal = "network_missing"
	RefusedNetworkNameTaken               Refusal = "network_name_taken"
	RefusedNetworkNotDeleted              Refusal = "network_not_deleted"
	RefusedNetworkNotRead                 Refusal = "network_not_read"
	RefusedNetworkNotSaved                Refusal = "network_not_saved"
	RefusedNetworkTooLarge                Refusal = "network_too_large"
	RefusedNetworksNotListed              Refusal = "networks_not_listed"
	RefusedNoSimulation                   Refusal = "no_simulation"
	RefusedNotADaemon                     Refusal = "not_a_daemon"
	RefusedPathDenied                     Refusal = "path_denied"
	RefusedPathMissing                    Refusal = "path_missing"
	RefusedPathReadOnly                   Refusal = "path_read_only"
	RefusedPcapAnalysisMissing            Refusal = "pcap_analysis_missing"
	RefusedPcapEmpty                      Refusal = "pcap_empty"
	RefusedPcapInvalid                    Refusal = "pcap_invalid"
	RefusedPcapNotAnalyzed                Refusal = "pcap_not_analyzed"
	RefusedPcapsNotListed                 Refusal = "pcaps_not_listed"
	RefusedProfileInvalid                 Refusal = "profile_invalid"
	RefusedProfileNotSaved                Refusal = "profile_not_saved"
	RefusedProfileRoleTaken               Refusal = "profile_role_taken"
	RefusedReplayCaptureUnusable          Refusal = "replay_capture_unusable"
	RefusedReplayNotStarted               Refusal = "replay_not_started"
	RefusedReplayNotStopped               Refusal = "replay_not_stopped"
	RefusedReplayRequestInvalid           Refusal = "replay_request_invalid"
	RefusedReplayUnavailable              Refusal = "replay_unavailable"
	RefusedRequestTooLarge                Refusal = "request_too_large"
	RefusedSavedWalkNotReopened           Refusal = "saved_walk_not_reopened"
	RefusedScenarioNotRead                Refusal = "scenario_not_read"
	RefusedScenarioNotRunning             Refusal = "scenario_not_running"
	RefusedSimulationRunning              Refusal = "simulation_running"
	RefusedSnoopNotConverted              Refusal = "snoop_not_converted"
	RefusedStopUnsaved                    Refusal = "stop_unsaved"
	RefusedSupportBundleNotCollected      Refusal = "support_bundle_not_collected"
	RefusedTooManyDeviceActions           Refusal = "too_many_device_actions"
	RefusedTooManyWalks                   Refusal = "too_many_walks"
	RefusedUpdateRequestKept              Refusal = "update_request_kept"
	RefusedWalkCaptureFailed              Refusal = "walk_capture_failed"
	RefusedWalkCaptureInvalid             Refusal = "walk_capture_invalid"
	RefusedWalkContentInvalid             Refusal = "walk_content_invalid"
	RefusedWalkFileUnnamed                Refusal = "walk_file_unnamed"
	RefusedWalkFileUnusable               Refusal = "walk_file_unusable"
	RefusedWalkMissing                    Refusal = "walk_missing"
	RefusedWalkModelWithoutProfile        Refusal = "walk_model_without_profile"
	RefusedWalkNameInvalid                Refusal = "walk_name_invalid"
	RefusedWalkNameTaken                  Refusal = "walk_name_taken"
	RefusedWalkNotAnalyzed                Refusal = "walk_not_analyzed"
	RefusedWalkNotCleaned                 Refusal = "walk_not_cleaned"
	RefusedWalkNotFixed                   Refusal = "walk_not_fixed"
	RefusedWalkNotReread                  Refusal = "walk_not_reread"
	RefusedWalkNotReverted                Refusal = "walk_not_reverted"
	RefusedWalkNotSanitized               Refusal = "walk_not_sanitized"
	RefusedWalkNotSaved                   Refusal = "walk_not_saved"
	RefusedWalkNotValidated               Refusal = "walk_not_validated"
	RefusedWalkOriginalNotKept            Refusal = "walk_original_not_kept"
	RefusedWalkRowsUnreadable             Refusal = "walk_rows_unreadable"
	RefusedWalkSize                       Refusal = "walk_size"
	RefusedWalkTypeWithoutProfile         Refusal = "walk_type_without_profile"
	RefusedWalkWithoutData                Refusal = "walk_without_data"
	RefusedWalkWithoutOriginal            Refusal = "walk_without_original"
	RefusedWalksNotListed                 Refusal = "walks_not_listed"
)

type refusalText struct {
	Message string `json:"message"`
	Hint    string `json:"hint"` // none for a fault
}

//go:embed locales/en/refusals.json
var refusalFile embed.FS

// text is r in English, which the answers, the log and the command line use.
// It is read anew each time: a refusal is rare, and the texts need no copy that
// lives as long as the daemon.
func (r Refusal) text() refusalText {
	data, err := refusalFile.ReadFile("locales/en/refusals.json")
	if err != nil {
		panic(err) // embedded above
	}
	var texts map[Refusal]refusalText
	if err = json.Unmarshal(data, &texts); err != nil {
		panic(err) // a test reads the same file
	}
	return texts[r]
}

// Refuse is the refusal r with the values that its text names.
func (r Refusal) Refuse(code apierr.Code, values apierr.Values) *apierr.Error {
	text := r.text()
	return apierr.New(code, fill(text.Message, values), fill(text.Hint, values)).WithText(string(r), values)
}

// Fault is r as a fault inside the daemon: what could not be done, and that the
// log at logPlace has the cause.
func (r Refusal) Fault(cause error, logPlace string, values apierr.Values) *apierr.Error {
	all := apierr.Values{"log": logPlace}
	maps.Copy(all, values)
	fault := r.Refuse(apierr.Internal, all)
	fault.Hint = fill(RefusedDaemonFault.text().Hint, all)
	return fault.WithCause(cause)
}

var placeholder = regexp.MustCompile(`\{\{(\w+)\}\}`)

// fill puts values into text, as the page's own library does.
func fill(text string, values apierr.Values) string {
	return placeholder.ReplaceAllStringFunc(text, func(found string) string {
		if value, ok := values[found[2:len(found)-2]]; ok {
			return fmt.Sprint(value)
		}
		return found
	})
}
