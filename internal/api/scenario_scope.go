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
	roots := scenarioroots.Under(s.libraryRoot())
	if path := s.configPath(); path != "" {
		roots = append(roots, filepath.Dir(path))
	}

	return roots
}

// loadCallerScenario is how every handler loads a scenario a caller sent. The
// daemon may read files the caller may not, so the document names files only
// inside scenarioRoots. configDir is the directory the document is saved in, or
// unsavedScenarioDir when it is not saved yet.
func (s *Server) loadCallerScenario(content []byte, configDir string) (*config.Config, error) {
	return config.LoadYAMLBytesManaged(content, configDir, s.scenarioRoots())
}

func (s *Server) libraryRoot() string {
	if s.library != nil {
		return s.library.Root()
	}

	return libraryroot.Default()
}

// unsavedScenarioDir is the directory the relative paths of an upload, a draft
// or a pasted scenario resolve against: the library's networks folder, which is
// where one goes when it is saved.
func (s *Server) unsavedScenarioDir() string {
	dir := libraryroot.Networks(s.libraryRoot())
	if absolute, err := filepath.Abs(dir); err == nil {
		dir = absolute
	}

	return dir
}
