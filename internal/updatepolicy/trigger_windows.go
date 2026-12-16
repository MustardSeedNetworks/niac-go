// SPDX-License-Identifier: BUSL-1.1

//go:build windows

package updatepolicy

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/MustardSeedNetworks/foundation/pkg/update"
	"golang.org/x/sys/windows"
)

// StartTrigger runs the update task now. Windows has no file watch for the
// task to start on, so without this an install request would wait for the
// task's daily run. The service runs as LocalSystem, which may start it.
func StartTrigger(ctx context.Context) error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return fmt.Errorf("locate schtasks.exe: %w", err)
	}
	_, err = update.ExecRunner(ctx, filepath.Join(system, "schtasks.exe"), "/Run", "/TN", WindowsUpdateTask)
	return err
}
