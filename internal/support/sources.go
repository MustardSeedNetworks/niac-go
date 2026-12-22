package support

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/scenarioroots"
)

// LibraryScenarios lists the scenarios a default bundle carries. A library
// with none is not an error: the manifest and the interface inventory are
// still worth sending.
func LibraryScenarios(root string) ([]string, error) {
	dir := filepath.Join(root, string(library.KindNetworks))
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", dir, err)
	}

	var scenarios []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		switch filepath.Ext(entry.Name()) {
		case ".yaml", ".yml":
			scenarios = append(scenarios, filepath.Join(dir, entry.Name()))
		}
	}
	sort.Strings(scenarios)
	return scenarios, nil
}

// InterfaceInventory renders what NIAC itself can see, which is the question
// support asks when a simulation binds nothing. A host where libpcap refuses
// to enumerate still produces a bundle, carrying the refusal.
func InterfaceInventory() []string {
	devices, err := capture.GetAllInterfaces()
	if err != nil {
		return []string{"interface enumeration failed: " + err.Error()}
	}

	inventory := make([]string, 0, len(devices))
	for _, device := range devices {
		fields := []string{device.Name}
		if device.Description != "" {
			fields = append(fields, device.Description)
		}
		for _, addr := range device.Addresses {
			fields = append(fields, addr.IP.String())
		}
		inventory = append(inventory, strings.Join(fields, " "))
	}
	return inventory
}

// WriteLibraryBundle writes a bundle of this host and every scenario in the
// library at root, or of the host alone when root is empty. A scenario that
// does not load is named in the manifest instead of stopping the bundle.
func WriteLibraryBundle(options BundleOptions, root string, out io.Writer) error {
	options.SkipUnreadable = true
	options.Interfaces = InterfaceInventory()
	if root != "" {
		scenarios, err := LibraryScenarios(root)
		if err != nil {
			return err
		}
		options.Configs = scenarios
		options.Roots = scenarioroots.Under(root)
	}
	return WriteBundle(options, out)
}
