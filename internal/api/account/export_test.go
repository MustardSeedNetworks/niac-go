// SPDX-License-Identifier: BUSL-1.1

package account

import "time"

// SetClock replaces the clock step-up grants are judged by.
func (a *Account) SetClock(now func() time.Time) { a.now = now }
