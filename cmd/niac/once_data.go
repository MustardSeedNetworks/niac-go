// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"fmt"
	"os"
	"os/user"
	"regexp"
	"runtime"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/runas"
)

// checkOnceData refuses a one-shot run by root in a data directory that another
// account can change, and names the command to use instead. The run keeps its
// account, so it would follow that account's links as root and leave files
// the service cannot replace. The Linux packages give the binary the network
// capabilities, so the service's account can do the run itself. macOS needs root
// for it, and there the service is root.
func checkOnceData(dataDir string) error {
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		return nil
	}
	account, err := runas.Controller(dataDir)
	if err != nil {
		return fmt.Errorf("check who can change the data directory %s: %w", dataDir, err)
	}
	if account == "" {
		return nil
	}
	next := "run this as that account"
	if _, err = user.Lookup(account); err == nil {
		next = "use `" + commandAs(account, os.Getenv("SUDO_USER"), os.Getenv("NIAC_LIBRARY_ROOT"), os.Args) + "`"
	}

	return fmt.Errorf("the data directory %s belongs to %s, not to root: %s", dataDir, account, next)
}

// commandAs is the command line that runs args as account. sudo drops the
// library root, so it is named again. Where the data is the caller's own, sudo
// kept their home directory: with -H the run has root's.
func commandAs(account, caller, libraryRoot string, args []string) string {
	words := []string{"sudo", "-u", shellWord(account)}
	if account == caller && libraryRoot == "" {
		words = []string{"sudo", "-H"}
	}
	if libraryRoot != "" {
		words = append(words, "NIAC_LIBRARY_ROOT="+shellWord(libraryRoot))
	}
	for _, arg := range args {
		words = append(words, shellWord(arg))
	}

	return strings.Join(words, " ")
}

// shellWord is word as a shell reads it back.
func shellWord(word string) string {
	if plain, _ := regexp.MatchString(`^[A-Za-z0-9_./:=,@%+-]+$`, word); plain {
		return word
	}

	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}
