// Package scenarioroots names the directories a scenario loaded for an API
// caller may come from, and may name files in. The daemon, the API and the
// library judge a path against the same list, so what one accepts the others do.
package scenarioroots

import (
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/niac-go/internal/builtins"
	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
)

// Under lists the scenario directories of a daemon whose content library is at
// libraryRoot. NIAC_CONFIGS_DIR replaces the built-in configs locations instead
// of preceding them, so a daemon started against isolated directories cannot
// resolve a config out of the invoking user's $HOME (P1-16). The library and
// the template search path are governed by their own settings and stay in the
// list either way.
func Under(libraryRoot string) []string {
	roots := []string{libraryroot.Networks(libraryRoot)}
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
	return append(roots, libraryroot.Walks(libraryRoot), filepath.Join(libraryRoot, libraryroot.PcapsDir))
}

// HomeConfigs is where an inline scenario is staged: configs below
// [libraryroot.Own], which needs no HOME. The Windows service has none (#3492).
func HomeConfigs() (string, bool) {
	own := libraryroot.Own()
	return filepath.Join(own, "configs"), own != ""
}
