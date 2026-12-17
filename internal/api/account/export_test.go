// SPDX-License-Identifier: BUSL-1.1

package account

import "time"

// SetClock replaces the clock step-up grants are judged by.
func (a *Account) SetClock(now func() time.Time) { a.now = now }

// Epoch is the epoch the session manager binds sessions for name to.
func (a *Account) Epoch(name string) uint64 { return a.epoch(name) }
