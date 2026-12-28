package daemon

import (
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/support"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// supportBundle writes the diagnostics an operator downloads from Settings:
// what `niac support-bundle` collects, with the end of this daemon's log.
func (d *Daemon) supportBundle(root string, out io.Writer) error {
	webhookURL, webhookErr := api.SavedAlertWebhook(d.cfg.DataDir)
	options := support.BundleOptions{
		CertDir:     d.cfg.CertDir,
		Token:       d.cfg.Token,
		WebhookURL:  webhookURL,
		WebhookErr:  webhookErr,
		SecretFiles: account.DirsUnder(d.cfg.DataDir).CodeFiles(),
	}
	if d.apiServer != nil {
		options.Secrets = d.apiServer.CredentialsInUse()
	}
	if d.cfg.RecentLog != nil {
		options.Log = d.cfg.RecentLog()
	}
	return support.WriteLibraryBundle(options, root, out)
}

// recordTokenFile tells the update verb which file holds the API tokens. The
// daemon serves without the record; only a rollback would then bring back
// removed tokens.
func (d *Daemon) recordTokenFile() {
	if d.cfg.DataDir == "" {
		return
	}
	if err := updatepolicy.RecordTokenFile(d.cfg.DataDir, d.cfg.TokenFile); err != nil {
		slog.Error("the API token file could not be recorded: check it for removed tokens after a rollback",
			"event", "update.token_file_not_recorded", "error", err)
	}
}

func backupLibrary(root string, out io.Writer) ([]string, error) {
	others, err := support.Backup(root, out)
	if errors.Is(err, support.ErrEmpty) || errors.Is(err, support.ErrNotLibrary) {
		err = fmt.Errorf("%w: %w", api.ErrNothingToBackUp, err)
	}
	return others, err
}

// restoreLibrary replaces the library at root with a backup, queued with the
// bundle installs that write the same tree.
func (d *Daemon) restoreLibrary(archive io.Reader, root string) ([]string, error) {
	d.packInstallMu.Lock()
	defer d.packInstallMu.Unlock()

	skipped, err := support.Restore(archive, root)
	if errors.Is(err, support.ErrLaterBackup) {
		err = fmt.Errorf("%w: %w", api.ErrLaterBackup, err)
	}
	return skipped, err
}
