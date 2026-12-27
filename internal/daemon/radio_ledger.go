// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"

	"github.com/MustardSeedNetworks/niac-go/internal/hostradio"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/storedfile"
)

const radioLedgerName = "radios.json"

// radioLedger is the file that names the host's Wi-Fi links NIAC took down,
// so the next start can raise them when this one crashes. Sessions start and
// stop under d.mu, which is what keeps two edits apart.
type radioLedger struct {
	directory string // empty keeps nothing, for a daemon without saved state
}

type radioLedgerRecord struct {
	Boot  string           `json:"boot"`
	Links []hostradio.Link `json:"links"`
}

func (d *Daemon) radioLedger() radioLedger {
	if d.cfg.RecoveryPath == "" {
		return radioLedger{}
	}
	return radioLedger{directory: filepath.Dir(d.cfg.RecoveryPath)}
}

func (l radioLedger) Lowered(link hostradio.Link) error {
	return l.edit(func(links []hostradio.Link) []hostradio.Link {
		if slices.Contains(links, link) {
			return links
		}
		return append(links, link)
	})
}

func (l radioLedger) Raised(link hostradio.Link) error {
	return l.edit(func(links []hostradio.Link) []hostradio.Link {
		return slices.DeleteFunc(links, func(held hostradio.Link) bool { return held == link })
	})
}

func (l radioLedger) edit(change func([]hostradio.Link) []hostradio.Link) error {
	if l.directory == "" {
		return nil
	}
	links, err := l.links()
	if err != nil {
		return err
	}
	links = change(links)
	if len(links) == 0 {
		if err = removeStateFile(l.directory, radioLedgerName); errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	data, err := storedfile.Format(1).Encode(radioLedgerRecord{Boot: hostradio.Boot(), Links: links})
	if err != nil {
		return err
	}
	return writeStateFile(l.directory, radioLedgerName, data)
}

// links reads the file. One from before a reboot names nothing: the host has
// set its links up anew since.
func (l radioLedger) links() ([]hostradio.Link, error) {
	root, err := os.OpenRoot(l.directory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	data, err := root.ReadFile(radioLedgerName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var record radioLedgerRecord
	if err = storedfile.Format(1).Decode(data, &record); storedfile.Unreadable(err) {
		aside, asideErr := fileformat.SetAside(root, radioLedgerName)
		if asideErr != nil {
			return nil, fmt.Errorf("%s cannot be set aside: %w", radioLedgerName, errors.Join(asideErr, err))
		}
		logging.Warningf("The record of Wi-Fi interfaces to bring up again (%s) is now %s: %v",
			radioLedgerName, aside, err)
		return nil, nil
	}
	if err != nil {
		return nil, storedfile.Advise(filepath.Join(l.directory, radioLedgerName),
			"NIAC no longer knows which Wi-Fi interfaces it took down. A restart of the computer brings them up", err)
	}
	if record.Boot != hostradio.Boot() {
		return nil, nil
	}
	return record.Links, nil
}

// raiseLoweredRadios brings up what a crashed run left down. It goes before
// session recovery, which takes the same radios again. A link that stays down
// is kept in the file for the next start.
func (d *Daemon) raiseLoweredRadios() {
	ledger := d.radioLedger()
	links, err := ledger.links()
	if err != nil {
		logging.Warningf("Could not read which Wi-Fi interfaces to bring up again: %v", err)
		return
	}
	for _, link := range links {
		if err = hostradio.Raise(context.Background(), link); err == nil {
			err = ledger.Raised(link)
		}
		if err != nil {
			logging.Warningf("Could not bring Wi-Fi interface %s up again after the last run: %v", link.Name, err)
			continue
		}
		logging.Infof("Wi-Fi interface %s is up again after an interrupted run", link.Name)
	}
}
