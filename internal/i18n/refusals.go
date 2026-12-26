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
	RefusedAlertPolicyInvalid     Refusal = "alert_policy_invalid"
	RefusedAlertPolicyNotSaved    Refusal = "alert_policy_not_saved"
	RefusedAlertPolicyStale       Refusal = "alert_policy_stale"
	RefusedAlertPolicyUnreadable  Refusal = "alert_policy_unreadable"
	RefusedConfigurationStale     Refusal = "configuration_stale"
	RefusedDaemonFault            Refusal = "daemon_fault"
	RefusedDeviceStale            Refusal = "device_stale"
	RefusedDiskFull               Refusal = "disk_full"
	RefusedFilesNotListed         Refusal = "files_not_listed"
	RefusedLiveUpdatesOff         Refusal = "live_updates_off"
	RefusedLiveUpdatesUnavailable Refusal = "live_updates_unavailable"
	RefusedNoSimulation           Refusal = "no_simulation"
	RefusedNotADaemon             Refusal = "not_a_daemon"
	RefusedPathDenied             Refusal = "path_denied"
	RefusedPathMissing            Refusal = "path_missing"
	RefusedPathReadOnly           Refusal = "path_read_only"
	RefusedRequestTooLarge        Refusal = "request_too_large"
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
