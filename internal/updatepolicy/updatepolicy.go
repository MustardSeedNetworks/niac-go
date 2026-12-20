// SPDX-License-Identifier: BUSL-1.1

// Package updatepolicy is NIAC's half of the in-place update (ADR 0012): the
// names its packages, services and install paths use. The mechanism lives in
// roots pkg/update; the daemon's checker and the update verb both read
// this one Product so they cannot disagree about what they update.
package updatepolicy

import "github.com/MustardSeedNetworks/roots/pkg/update"

// WindowsUpdateTask is the scheduled task the MSI registers to run
// `niac update --scheduled` as SYSTEM (update-task-name in release.yml).
const WindowsUpdateTask = "NiAC Update"

// Product is NIAC's update policy. Only the niac package is updated: the
// niac-content package is separate and keeps the version it was installed at.
func Product() update.Product {
	return update.Product{
		Name:           "niac",
		Repository:     "MustardSeedNetworks/niac-go",
		LaunchdLabel:   "com.niac",
		DarwinBinary:   "/usr/local/niac/niac",
		WindowsService: "NiACSimulator",
	}
}
