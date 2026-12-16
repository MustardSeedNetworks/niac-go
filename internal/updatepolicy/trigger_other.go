// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package updatepolicy

import "context"

// StartTrigger has nothing to do here: niac-update.path (systemd) and the
// com.niac.update WatchPaths (launchd) start the update when the request
// file changes.
func StartTrigger(context.Context) error { return nil }
