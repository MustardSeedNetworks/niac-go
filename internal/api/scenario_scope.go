package api

import (
	"path/filepath"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/scenarioroots"
)

// scenarioRoots lists the directories a scenario sent to the API may name files
// in: the ones the daemon starts scenarios from, and the directory of the
// configuration it is running.
func (s *Server) scenarioRoots() []string {
	libraryRoot := libraryroot.Default()
	if s.library != nil {
		libraryRoot = s.library.Root()
	}
	roots := scenarioroots.Under(libraryRoot)
	if path := s.configPath(); path != "" {
		roots = append(roots, filepath.Dir(path))
	}

	return roots
}

// loadCallerScenario is how every handler loads a scenario a caller sent. The
// daemon may read files the caller may not, so the document names files only
// inside scenarioRoots. configDir is the directory the document is saved in,
// or empty when it has none yet.
func (s *Server) loadCallerScenario(content []byte, configDir string) (*config.Config, error) {
	return config.LoadYAMLBytesManaged(content, configDir, s.scenarioRoots())
}
