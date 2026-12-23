// SPDX-License-Identifier: BUSL-1.1

// Package updatepolicy is NIAC's half of the in-place update (ADR 0012): the
// names its packages, services and install paths use. The mechanism lives in
// roots pkg/update; the daemon's checker and the update verb both read
// this one Product so they cannot disagree about what they update.
package updatepolicy

import (
	"context"
	"errors"

	"github.com/MustardSeedNetworks/roots/pkg/update"
)

// WindowsUpdateTask is the scheduled task the MSI registers to run
// `niac update --scheduled` as SYSTEM (update-task-name in release.yml).
const WindowsUpdateTask = "NiAC Update"

// StartTrigger starts the update a request asks for. Only Windows needs it:
// niac-update.path (systemd) and com.niac.update's WatchPaths (launchd) start
// it when the request file changes.
func StartTrigger(ctx context.Context) error { return update.StartWindowsTask(ctx, WindowsUpdateTask) }

// Product is NIAC's update policy. The niac-content package follows it where it
// is installed (see FollowWithContent).
func Product() update.Product {
	return update.Product{
		Name:           "niac",
		Repository:     "MustardSeedNetworks/niac-go",
		LaunchdLabel:   "com.niac",
		DarwinBinary:   "/usr/local/niac/niac",
		WindowsService: "NiACSimulator",
		// upgrade-code and install-dir-name in release.yml.
		WindowsPackage: update.WindowsPackage{
			UpgradeCode: "EFE13CD1-D0A3-4C3F-8472-45E4B792E7BE",
			InstallDir:  "NiAC",
		},
		// The Windows service's log. A rollback must not lose the lines that
		// say why it was needed.
		KeepOnRollback: []string{"logs"},
	}
}

// Extend adds NIAC's own work to an update: the niac-content package follows it,
// and the API token file stays as it is when the update is taken back. The
// function it returns says what of that could not be done.
func Extend(ctx context.Context, u *update.Updater) func() error {
	var dropped error
	u.AfterRestore = func(ctx context.Context, current, prepared string) error {
		// The updater gives the live data directory only on a second run.
		again := current == u.DataDir
		if !again {
			dropped = nil
		}
		err := KeepTokenFile(ctx, current, prepared, again)
		if errors.Is(err, ErrTokensDropped) {
			dropped, err = errors.Join(dropped, err), nil
		}

		return err
	}
	content := FollowWithContent(ctx, u)

	return func() error { return errors.Join(dropped, content()) }
}
