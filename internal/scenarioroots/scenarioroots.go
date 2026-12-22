// Package scenarioroots names the directories a scenario loaded for an API
// caller may come from, and may name files in. The daemon, the API and the
// library judge a path against the same list, so what one accepts the others do.
package scenarioroots

import (
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/niac-go/internal/api/builtins"
)

// Under lists the scenario directories of a daemon whose content library is at
// libraryRoot. NIAC_CONFIGS_DIR replaces the built-in configs locations instead
// of preceding them, so a daemon started against isolated directories cannot
// resolve a config out of the invoking user's $HOME (P1-16). The library and
// the template search path are governed by their own settings and stay in the
// list either way.
func Under(libraryRoot string) []string {
	roots := []string{filepath.Join(libraryRoot, "networks")}
	if custom := os.Getenv("NIAC_CONFIGS_DIR"); custom != "" {
		roots = append([]string{custom}, roots...)
	} else {
		roots = append(roots, "configs", "/var/lib/niac/configs")
		if home, ok := HomeConfigs(); ok {
			roots = append(roots, home)
		}
	}
	// A bare configuration name takes the first root holding it, so the
	// directories that hold walks and captures come after every one that holds
	// scenarios.
	roots = append(roots, builtins.Dirs()...)
	return append(roots, filepath.Join(libraryRoot, "walks"), filepath.Join(libraryRoot, "pcaps"))
}

// HomeConfigs is <home>/.niac/configs, where an inline scenario is staged.
// The home comes from os.UserHomeDir rather than $HOME: the Windows service
// runs as SYSTEM with no HOME set, and its home is the system profile (#3492).
func HomeConfigs() (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	return filepath.Join(home, ".niac", "configs"), true
}
