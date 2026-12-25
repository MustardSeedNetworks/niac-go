// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/atomicfile"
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
// none or it cannot be read. The support bundle scrubs it from the log.
func SavedAlertWebhook(dataDir string) string {
	policy, err := loadAlertPolicy(dataDir)
	if err != nil {
		return ""
	}

	return policy.WebhookURL
}

func loadAlertPolicy(dataDir string) (AlertConfig, error) {
	root, err := os.OpenRoot(dataDir)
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
	if err = json.Unmarshal(data, &policy); err != nil {
		return AlertConfig{}, fmt.Errorf("parse %s: %w", filepath.Join(dataDir, alertPolicyName), err)
	}
	if findings := validateAlertConfig(policy); len(findings) > 0 {
		return AlertConfig{}, fmt.Errorf("%s: %s: %s",
			filepath.Join(dataDir, alertPolicyName), findings[0].Field, findings[0].Reason)
	}

	return policy, nil
}

// saveAlertPolicy stores the policy, then applies it, so a policy in force is
// always one the next start will load. A save made from another version than the
// one in force is errAlertPolicyChanged.
func (s *Server) saveAlertPolicy(policy AlertConfig, revision string) error {
	data, err := json.MarshalIndent(policy, "", "  ")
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
	if err = atomicfile.WriteFileIn(root, alertPolicyName, append(data, '\n'), alertPolicyMode); err != nil {
		return err
	}
	s.updateAlertConfig(policy)

	return nil
}

func alertPolicyUnreadable(err error) error {
	return apierr.Wrap(err, apierr.Internal, "The saved alert policy could not be read, so no alerts are sent.",
		"The service log names the file. Delete "+alertPolicyName+
			" from the data directory, restart NIAC, and save the policy again.")
}
