// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/atomicfile"
	"github.com/MustardSeedNetworks/roots/pkg/fileformat"

	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
	"github.com/MustardSeedNetworks/niac-go/internal/storedfile"
)

// alertPolicyName is the saved alert policy, beside update.json in the data
// directory. The webhook address can carry its own credential, so only the
// service account reads it.
const (
	alertPolicyName = "alerts.json"
	alertPolicyMode = 0o600
)

var errAlertPolicyChanged = errors.New("the alert policy changed after it was loaded")

// alertPolicyRevision identifies a policy by its two fields.
func alertPolicyRevision(policy AlertConfig) string {
	return revisionOf(fmt.Appendf(nil, "%d\n%s", policy.PacketsThreshold, policy.WebhookURL))
}

// openAlertPolicy applies the policy saved by an earlier run. A file that
// cannot be used does not stop the daemon, whose simulations do not depend on
// it: alerting stays off, and the Alerts page says why instead of showing a
// blank policy.
func (s *Server) openAlertPolicy() {
	policy, err := loadAlertPolicy(s.cfg.DataDir)
	if err != nil {
		s.logger.Error("the saved alert policy cannot be used; no alerts are sent until it is saved again",
			"event", "alerts.policy_unreadable", "error", err)
	}

	s.alertMu.Lock()
	defer s.alertMu.Unlock()
	s.alert, s.alertPolicyErr = policy, err
	s.publishWebhookSecrets()
}

// SavedAlertWebhook is the webhook URL saved under dataDir, or "" when there is
// none. The support bundle scrubs it from the log. The error is for a policy that
// cannot be read, or that was set aside: the log can hold an address from it.
func SavedAlertWebhook(dataDir string) (string, error) {
	policy, err := loadAlertPolicy(dataDir)
	if err != nil {
		return "", err
	}
	aside, err := storedfile.Asides(filepath.Join(dataDir, alertPolicyName))
	if errors.Is(err, fs.ErrNotExist) {
		err = nil // no data directory yet
	}
	if len(aside) > 0 {
		err = fmt.Errorf("%s can hold an earlier webhook address", strings.Join(aside, ", "))
	}

	return policy.WebhookURL, err
}

// openFolder is [os.OpenRoot], which would wait for the other end of a pipe at path. The
// slash has the system refuse whatever is no folder.
func openFolder(path string) (*os.Root, error) {
	if path == "" {
		return nil, fs.ErrNotExist
	}
	return os.OpenRoot(path + string(filepath.Separator))
}

func loadAlertPolicy(dataDir string) (AlertConfig, error) {
	root, err := openFolder(dataDir)
	if err != nil {
		return AlertConfig{}, fmt.Errorf("open the data directory: %w", err)
	}
	defer func() { _ = root.Close() }()

	// Opening a pipe would wait for its other end.
	if info, statErr := root.Stat(alertPolicyName); statErr == nil && !info.Mode().IsRegular() {
		return AlertConfig{}, fmt.Errorf("the alert policy %s is not a file", alertPolicyName)
	}
	data, err := root.ReadFile(alertPolicyName)
	if errors.Is(err, fs.ErrNotExist) {
		return AlertConfig{}, nil
	}
	if err != nil {
		return AlertConfig{}, fmt.Errorf("read the alert policy: %w", err)
	}
	var policy AlertConfig
	if err = storedfile.Format(1).Decode(data, &policy); err != nil {
		return AlertConfig{}, storedfile.Advise(filepath.Join(dataDir, alertPolicyName),
			"no alerts are sent until you save them again", err)
	}
	if findings := validateAlertConfig(policy); len(findings) > 0 {
		return AlertConfig{}, fmt.Errorf("%s: %s: %s",
			filepath.Join(dataDir, alertPolicyName), findings[0].Field, findings[0].Reason)
	}

	return policy, nil
}

// saveAlertPolicy stores the policy, then applies it, so a policy in force is
// always one the next start will load. A save made from another version than the
// one in force is errAlertPolicyChanged. A saved policy that cannot be used stays
// beside the new one.
func (s *Server) saveAlertPolicy(policy AlertConfig, revision string) error {
	data, err := storedfile.Format(1).Encode(policy)
	if err != nil {
		return fmt.Errorf("encode the alert policy: %w", err)
	}

	s.alertSaveMu.Lock()
	defer s.alertSaveMu.Unlock()
	if revision != anyRevision && revision != alertPolicyRevision(s.getAlertConfig()) {
		return errAlertPolicyChanged
	}

	root, err := os.OpenRoot(s.cfg.DataDir)
	if err != nil {
		return fmt.Errorf("open the data directory: %w", err)
	}
	defer func() { _ = root.Close() }()
	if _, unusable := loadAlertPolicy(s.cfg.DataDir); unusable != nil {
		if err = s.keepAlertPolicy(root, unusable); err != nil {
			return err
		}
	}
	if err = atomicfile.WriteFileIn(root, alertPolicyName, data, alertPolicyMode); err != nil {
		return err
	}
	s.updateAlertConfig(policy)

	return nil
}

func (s *Server) keepAlertPolicy(root *os.Root, unusable error) error {
	aside, err := fileformat.KeepBeside(root, alertPolicyName, func(aside string, old []byte) error {
		return atomicfile.WriteFileIn(root, aside, old, alertPolicyMode)
	})
	if err != nil {
		return fmt.Errorf("the alert policy that is there cannot be kept, so nothing was changed: %w", err)
	}
	s.logger.Warn("the alert policy that could not be used is kept beside the new one",
		"event", "alerts.policy_kept", "kept", aside, "error", unusable)

	return nil
}

func alertPolicyUnreadable(err error) error {
	return i18n.RefusedAlertPolicyUnreadable.Refuse(apierr.Internal, apierr.Values{"file": alertPolicyName}).
		WithCause(err)
}
