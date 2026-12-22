// SPDX-License-Identifier: BUSL-1.1

// Package updatepolicy is NIAC's half of the in-place update (ADR 0012): the
// names its packages, services and install paths use. The mechanism lives in
// roots pkg/update; the daemon's checker and the update verb both read
// this one Product so they cannot disagree about what they update.
package updatepolicy

import (
	"context"

	"github.com/MustardSeedNetworks/roots/pkg/update"
)

// WindowsUpdateTask is the scheduled task the MSI registers to run
// `niac update --scheduled` as SYSTEM (update-task-name in release.yml).
const WindowsUpdateTask = "NiAC Update"

// StartTrigger starts the update a request asks for. Only Windows needs it:
// niac-update.path (systemd) and com.niac.update's WatchPaths (launchd) start
// it when the request file changes.
func StartTrigger(ctx context.Context) error { return update.StartWindowsTask(ctx, WindowsUpdateTask) }

// Product is NIAC's update policy. Only the niac package is updated: the
// niac-content package is separate and keeps the version it was installed at.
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
	}
}
