package daemon

import (
	"io"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

// supportBundle writes the diagnostics an operator downloads from Settings:
// what `niac support-bundle` collects, with the end of this daemon's log.
func (d *Daemon) supportBundle(root string, out io.Writer) error {
	options := support.BundleOptions{
		CertDir:    d.cfg.CertDir,
		Token:      d.cfg.Token,
		WebhookURL: api.SavedAlertWebhook(d.cfg.DataDir),
	}
	if d.apiServer != nil {
		options.Secrets = d.apiServer.CredentialsInUse()
	}
	if d.cfg.RecentLog != nil {
		options.Log = d.cfg.RecentLog()
	}
	return support.WriteLibraryBundle(options, root, out)
}

// restoreLibrary replaces the library at root with a backup, queued with the
// bundle installs that write the same tree.
func (d *Daemon) restoreLibrary(archive io.Reader, root string) error {
	d.packInstallMu.Lock()
	defer d.packInstallMu.Unlock()

	return support.Restore(archive, root)
}
