package library

import (
	"errors"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// networkCheck is what listing a network file learns by loading it.
type networkCheck struct {
	description string
	useCase     string
	devices     int
	// problem is the first reason `niac validate` would refuse the file, on
	// one line, or "" when it is valid.
	problem string
	// segments is set when the file declares segments, whose `config:` files
	// are its siblings in networks/: its verdict can change when they do.
	segments bool
}

// checkNetwork loads path as the daemon does when it starts it: the check of
// `niac validate`, with the files it names confined to roots.
//
// The list used to decode only enough YAML to count devices, so a network the
// strict loader rejected was listed as ok and failed on start (#2202). A file
// that loads is counted from what the loader built, which has one device per
// authored top-level entry; only a file the loader refuses is parsed a second
// time to count, so a valid multi-megabyte pack is parsed once.
func checkNetwork(path string, data []byte, roots []string) networkCheck {
	description, useCase := parseHeaderMetadata(data)
	check := networkCheck{description: description, useCase: useCase}
	cfg, _, err := config.LoadYAMLManaged(path, roots)
	if err != nil {
		check.devices = countDevices(data)
		check.problem = firstLoadError(err)
		return check
	}
	check.devices = len(cfg.Devices)
	check.segments = len(cfg.Segments) > 0
	result := fabric.Validate(cfg, path)
	if !result.HasErrors() {
		return check
	}
	first := result.Errors[0]
	check.problem = first.Message
	if first.Field != "" {
		check.problem = first.Field + ": " + first.Message
	}
	return check
}

// firstLoadError reduces a load failure to its first line. A strict decode
// reports every unknown field of the file in one multi-line error; the first
// is enough to tell an operator what to fix.
func firstLoadError(err error) string {
	var typeErr *yaml.TypeError
	if errors.As(err, &typeErr) && len(typeErr.Errors) > 0 {
		return typeErr.Errors[0]
	}
	line, _, _ := strings.Cut(err.Error(), "\n")
	return line
}
