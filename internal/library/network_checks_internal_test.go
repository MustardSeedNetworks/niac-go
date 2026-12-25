package library

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

const (
	checkedRouter = `# Description: one router
devices:
  - name: r1
    mac: "02:00:00:00:01:01"
    ips: ["10.0.0.1"]
`
	checkedSegments = `segments:
  - tag: 200
    config: checked-child.yaml
`
	checkedChild = `devices:
  - name: child-r1
    mac: "02:00:00:00:02:01"
    ips: ["10.0.0.2"]
`
)

// openCheckedLibrary opens a library in a temp dir with walks/ already
// populated, so the starter-walk bootstrap leaves it alone.
func openCheckedLibrary(t *testing.T) *Library {
	t.Helper()
	root := t.TempDir()
	walks := filepath.Join(root, string(KindWalks))
	if err := os.MkdirAll(walks, 0o755); err != nil {
		t.Fatal(err)
	}
	seed := []byte(".1.3.6.1.2.1.1.5.0 = STRING: seed\n")
	if err := os.WriteFile(filepath.Join(walks, "seed.walk"), seed, 0o600); err != nil {
		t.Fatal(err)
	}
	lib, err := Open(root)
	if err != nil {
		t.Fatalf("open library: %v", err)
	}
	return lib
}

// loadsSoFar reports how many files lib's lists have loaded.
func loadsSoFar(lib *Library) int {
	lib.checks.mu.Lock()
	defer lib.checks.mu.Unlock()
	return lib.checks.loads
}

func writeLibraryFile(t *testing.T, lib *Library, kind Kind, name, content string) {
	t.Helper()
	path := filepath.Join(lib.SubDir(kind), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	// A rewrite of the same length inside one mtime tick would look
	// unchanged; real edits are seconds apart, so move the clock on.
	later := time.Now().Add(time.Duration(len(content)) * time.Millisecond)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
}

func listOrFail(t *testing.T, lib *Library) map[string]NetworkEntry {
	t.Helper()
	entries, err := lib.ListNetworks()
	if err != nil {
		t.Fatalf("ListNetworks: %v", err)
	}
	byName := make(map[string]NetworkEntry, len(entries))
	for _, entry := range entries {
		byName[entry.Name] = entry
	}
	return byName
}

// TestListNetworksNeverGeneratesPacks pins that the shipped packs are listed
// from metadata: generating one takes a second or more, and the list is what
// the Simulation page waits on before anything can be picked.
func TestListNetworksNeverGeneratesPacks(t *testing.T) {
	catalog := exampleCatalog()
	var read atomic.Int64
	for i := range catalog {
		catalog[i].content = func() ([]byte, error) {
			read.Add(1)
			return nil, nil
		}
	}
	rows := exampleEntries(catalog, nil)
	if n := read.Load(); n != 0 {
		t.Fatalf("listing the examples read %d documents, want 0", n)
	}

	byName := make(map[string]NetworkEntry, len(rows))
	for _, row := range rows {
		byName[row.Name] = row
	}
	for _, pack := range scenario.Packs() {
		row, ok := byName[pack.ID]
		if !ok {
			t.Fatalf("pack %s missing from the list", pack.ID)
		}
		if row.DeviceCount != pack.Manifest.DeviceCount || row.DeviceCount == 0 {
			t.Errorf("pack %s lists %d devices, manifest says %d", pack.ID, row.DeviceCount, pack.Manifest.DeviceCount)
		}
	}
}

// TestListNetworksLoadsOnlyWhatChanged walks one library through the changes
// a verdict depends on and counts how many files each list loads.
func TestListNetworksLoadsOnlyWhatChanged(t *testing.T) {
	lib := openCheckedLibrary(t)
	writeLibraryFile(t, lib, KindNetworks, "router.yaml", checkedRouter)
	writeLibraryFile(t, lib, KindNetworks, "checked-child.yaml", checkedChild)
	writeLibraryFile(t, lib, KindNetworks, "multi.yaml", checkedSegments)

	steps := []struct {
		name   string
		change func()
		loads  int
	}{
		{"first list loads every file", func() {}, 3},
		{"unchanged library loads nothing", func() {}, 0},
		{"edited file is loaded again", func() {
			writeLibraryFile(t, lib, KindNetworks, "router.yaml", checkedRouter+"# edited\n")
		}, 2}, // router.yaml, and multi.yaml because a sibling changed
		{"changed walk reloads every file", func() {
			writeLibraryFile(t, lib, KindWalks, "seed.walk", ".1.3.6.1.2.1.1.5.0 = STRING: changed\n")
		}, 3},
		{"new sibling reloads only itself and segment users", func() {
			writeLibraryFile(t, lib, KindNetworks, "other.yaml", checkedRouter)
		}, 2}, // other.yaml, multi.yaml
		{"removed file is forgotten without loading", func() {
			if err := os.Remove(filepath.Join(lib.SubDir(KindNetworks), "other.yaml")); err != nil {
				t.Fatal(err)
			}
		}, 1}, // multi.yaml
	}
	for _, step := range steps {
		step.change()
		before := loadsSoFar(lib)
		listOrFail(t, lib)
		if got := loadsSoFar(lib) - before; got != step.loads {
			t.Errorf("%s: loaded %d files, want %d", step.name, got, step.loads)
		}
	}
	if _, ok := lib.checks.entries["other.yaml"]; ok {
		t.Error("removed file still has a cached verdict")
	}
}

// TestListNetworksSegmentVerdictFollowsItsConfig pins that a network whose
// segment names a sibling file is re-judged when that file appears or goes.
func TestListNetworksSegmentVerdictFollowsItsConfig(t *testing.T) {
	lib := openCheckedLibrary(t)
	writeLibraryFile(t, lib, KindNetworks, "multi.yaml", checkedSegments)
	if row := listOrFail(t, lib)["multi"]; row.Valid {
		t.Fatal("multi.yaml listed valid while its segment config is missing")
	}
	writeLibraryFile(t, lib, KindNetworks, "checked-child.yaml", checkedChild)
	if row := listOrFail(t, lib)["multi"]; !row.Valid {
		t.Fatalf("multi.yaml still invalid once its segment config exists: %s", row.Error)
	}
}

// TestListNetworksConcurrentColdListsShareOneLoad is the request pile-up the
// installed daemon hit: the browser retried a list that outran the write
// timeout, and every retry loaded every file again beside the first.
func TestListNetworksConcurrentColdListsShareOneLoad(t *testing.T) {
	lib := openCheckedLibrary(t)
	writeLibraryFile(t, lib, KindNetworks, "router.yaml", checkedRouter)
	writeLibraryFile(t, lib, KindNetworks, "other.yaml", checkedRouter)

	const lists = 8
	var wg sync.WaitGroup
	errs := make(chan error, lists)
	for range lists {
		wg.Go(func() {
			if _, err := lib.ListNetworks(); err != nil {
				errs <- err
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("ListNetworks: %v", err)
	}
	if got := loadsSoFar(lib); got != 2 {
		t.Fatalf("%d concurrent lists loaded %d files, want each of the 2 files once", lists, got)
	}
}

// TestCheckNetworkCountsLikeTheListUsedTo pins that counting devices from the
// loaded config gives the number the raw YAML count gave, for every shipped
// template that loads.
func TestCheckNetworkCountsLikeTheListUsedTo(t *testing.T) {
	lib := openCheckedLibrary(t)
	for _, shipped := range exampleCatalog() {
		if shipped.sizeBytes == 0 {
			continue // a pack: generating every one here is the slow path this file avoids
		}
		data, err := shipped.content()
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(lib.SubDir(KindNetworks), shipped.name+".yaml")
		if err = os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		check := checkNetwork(path, data, []string{filepath.Dir(path)})
		if check.devices != countDevices(data) {
			t.Errorf("%s: loader counts %d devices, YAML has %d", shipped.name, check.devices, countDevices(data))
		}
	}
}

// A file with a setting NIAC does not have is listed with the line and the name of
// that setting, and the files beside it stay usable.
func TestListNetworksNamesAnUnknownSetting(t *testing.T) {
	lib := openCheckedLibrary(t)
	writeLibraryFile(t, lib, KindNetworks, "router.yaml", checkedRouter)
	writeLibraryFile(t, lib, KindNetworks, "clinic.yaml", checkedRouter+`    dhcp:
      domain_name_server: 10.0.0.53
`)

	rows := listOrFail(t, lib)
	if row := rows["clinic"]; row.Valid || !strings.Contains(row.Error, "line 7: field domain_name_server not found") {
		t.Errorf("clinic.yaml: valid %t, error %q", row.Valid, row.Error)
	}
	if row := rows["router"]; !row.Valid {
		t.Errorf("router.yaml is not usable beside it: %s", row.Error)
	}
}
