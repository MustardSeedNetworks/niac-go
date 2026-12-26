package api

import (
	"errors"
	"fmt"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// validateScenarioYAML runs the whole authoring check -- semantic validation
// followed by the configuration half of the fabric compile -- over raw YAML,
// and returns one detail per finding.
//
// This is the single entry point every authoring surface uses, so a file that
// `niac validate` accepts is a file the daemon will start, and a file either
// one refuses is refused everywhere with the same codes (P1b-4). Surfaces used
// to disagree: the library accepted whatever parsed, and `niac validate` never
// ran the compiler at all.
func (s *Server) validateScenarioYAML(content []byte) []apierr.Detail {
	cfg, err := s.loadCallerScenario(content, s.unsavedScenarioDir())
	if err != nil {
		return loadFindings("", err)
	}
	return validateScenarioConfig(cfg)
}

// loadFindings is what is wrong with a file that does not load: each setting that a
// rule refused, or the one place where its text cannot be read, in field.
func loadFindings(field string, err error) []apierr.Detail {
	if invalid, ok := errors.AsType[*converter.InvalidError](err); ok {
		return invalid.Findings
	}
	return []apierr.Detail{yamlFinding(field, err)}
}

// yamlFinding is a YAML parse failure as one finding, its line in the field
// rather than repeated at the head of the reason.
func yamlFinding(field string, err error) apierr.Detail {
	line, message := parseYAMLError(err)
	return detailAt(field, strings.TrimPrefix(message, fmt.Sprintf("line %d: ", line)), line, 0)
}

// validateScenarioConfig is validateScenarioYAML for an already-parsed config.
func validateScenarioConfig(cfg *config.Config) []apierr.Detail {
	if result := config.NewValidator("").Validate(cfg); result.HasErrors() {
		return validationErrorDetails(result)
	}
	// A flat scenario carries no networks for the compiler to resolve against,
	// and reading its interfaces would invent findings no other surface
	// reports. fabric.IsRouted is the one predicate that decides this.
	if !fabric.IsRouted(cfg) {
		return nil
	}
	report := fabric.CompileConfig(cfg)
	if report.Safe {
		return nil
	}
	return diagnosticDetails(report.Diagnostics)
}

// diagnosticDetails renders compiler findings as error details, keeping the
// stable code so a client can classify a finding without matching its text.
func diagnosticDetails(diagnostics []fabric.Diagnostic) []apierr.Detail {
	details := make([]apierr.Detail, 0, len(diagnostics))
	for _, diagnostic := range diagnostics {
		details = append(details, apierr.Detail{
			Field: diagnostic.Field, Reason: diagnostic.Message, Text: diagnostic.Text,
		})
	}
	return details
}
