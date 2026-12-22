package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/supervise"

	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// policyWatchInterval is how often the policy file is checked for a change.
// A stat every two seconds is nothing, and it works the same on every OS and
// file system, where change notifications do not.
const policyWatchInterval = 2 * time.Second

// ReloadAttachmentPolicies re-reads the policy file and approves the daemon's
// --attachment-policy flags merged with it, so `niac attachment-policy add`
// and `remove` apply without a restart (which would stop every running
// scenario). A file that cannot be trusted or parsed, or that contradicts the
// flags, changes nothing: the daemon keeps approving what it did, and the
// error says why. A scenario already running on an interface the file no
// longer approves keeps running; approval is checked when a scenario starts.
func (d *Daemon) ReloadAttachmentPolicies() error {
	path := d.cfg.AttachmentPolicyFile
	if path == "" {
		return nil
	}
	// Held from the read on: an administrator's change writes the file and the
	// approvals under this lock, and one made after an unlocked read would be
	// overwritten with what the file held before it.
	d.policyMu.Lock()
	defer d.policyMu.Unlock()
	fromFile, err := attachpolicy.File(path, d.cfg.AttachmentPolicyTrust).Load()
	if err != nil {
		return fmt.Errorf("reload %s: %w; the daemon keeps its current approvals", path, err)
	}
	merged := attachpolicy.Merge(d.cfg.AttachmentPolicyFlags, fromFile)
	if err = attachpolicy.Validate(merged); err != nil {
		return fmt.Errorf("reload %s: it contradicts the --attachment-policy flags: %w; "+
			"the daemon keeps its current approvals", path, err)
	}
	d.cfg.AttachmentPolicies = merged
	entries := make([]string, len(merged))
	for i, policy := range merged {
		entries[i] = attachpolicy.Format(policy)
	}
	logging.Infof("Attachment policy reloaded from %s: %d approved (%s)",
		path, len(merged), strings.Join(entries, ", "))
	return nil
}

// fileStamp is what changes when the policy file is rewritten. Edit replaces
// the file by rename, so a new inode shows up as a new modification time and,
// usually, size.
type fileStamp struct {
	exists  bool
	size    int64
	modTime time.Time
}

func stampOf(path string) fileStamp {
	info, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{exists: true, size: info.Size(), modTime: info.ModTime()}
}

// watchAttachmentPolicyFile reloads the policy file when it starts and whenever
// the file's stamp changes. The first reload picks up an edit made between the
// daemon's own load and the first stamp, or while a faulted watcher was down.
func (d *Daemon) watchAttachmentPolicyFile(ctx context.Context, interval time.Duration) {
	last := stampOf(d.cfg.AttachmentPolicyFile)
	d.reloadWatchedPolicies()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			stamp := stampOf(d.cfg.AttachmentPolicyFile)
			if stamp == last {
				continue
			}
			last = stamp
			d.reloadWatchedPolicies()
		}
	}
}

func (d *Daemon) reloadWatchedPolicies() {
	err := d.ReloadAttachmentPolicies()
	switch {
	case err == nil:
	case errors.Is(err, fs.ErrPermission):
		logging.Warningf("%v", err)
	default:
		logging.Errorf("%v", err)
	}
}

// policyWatchRestarts is how many times a faulted watcher is restarted; a
// restart reloads the file, so an edit made meanwhile is not lost.
const policyWatchRestarts = 3

func (d *Daemon) startAttachmentPolicyWatch() {
	if d.cfg.AttachmentPolicyFile == "" {
		return
	}
	workers := supervise.New(nil)
	workers.Add("attachment-policy-watch", supervise.RestartN(policyWatchRestarts), func(ctx context.Context) error {
		d.watchAttachmentPolicyFile(ctx, policyWatchInterval)
		return nil
	})
	workers.Start(context.Background())
	d.policyWatch = workers
}

func (d *Daemon) stopAttachmentPolicyWatch(ctx context.Context) {
	if d.policyWatch == nil {
		return
	}
	if err := d.policyWatch.Stop(ctx); err != nil {
		logging.Errorf("Error stopping the attachment policy watch: %v", err)
	}
}
