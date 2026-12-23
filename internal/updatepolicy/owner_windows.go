// SPDX-License-Identifier: BUSL-1.1

package updatepolicy

import "os"

// copyOwner has nothing to do: a file inherits the data directory's access
// list, and SYSTEM, which runs both the service and the verb, owns it.
func copyOwner(_, _ *os.Root, _ string) error { return nil }
