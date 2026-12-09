// SPDX-License-Identifier: BUSL-1.1

//go:build !linux

package main

import "github.com/spf13/cobra"

// platformPolicyCommands is empty: only the Linux package runs its daemon
// unprivileged and needs the root helper (ADR 0010).
func platformPolicyCommands() []*cobra.Command { return nil }
