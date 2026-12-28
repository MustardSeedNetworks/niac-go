// SPDX-License-Identifier: BUSL-1.1

package updatepolicy

import "os"

// copyOwner has nothing to do: a file inherits the data directory's access
// list, and SYSTEM, which runs both the service and the verb, owns it.
func copyOwner(_ *os.Root, _ string, _ *os.Root, _ string) error { return nil }

// copyFileOwner is copyOwner for a file that is open.
func copyFileOwner(_ *os.Root, _ string, _ *os.File) error { return nil }

// openNonblock is nothing on Windows, which has no pipes in directories.
const openNonblock = 0
