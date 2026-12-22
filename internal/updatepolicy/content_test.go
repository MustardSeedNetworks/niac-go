// SPDX-License-Identifier: BUSL-1.1

package updatepolicy_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/release"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

var errHost = errors.New("no")

// host is a machine with a package manager: what is installed, and every
// install asked of it.
type host struct {
	version  string // of niac-content; empty when it is not installed
	refuse   bool   // the package manager refuses the content package
	installs []string
}

func (h *host) run(_ context.Context, name string, args ...string) ([]byte, error) {
	command := strings.Join(append([]string{name}, args...), " ")
	switch {
	case name == "dpkg-query" && h.version != "":
		return []byte("installed " + h.version), nil
	case strings.HasPrefix(command, "rpm -q") && h.version != "":
		return []byte(h.version), nil
	case name == "dpkg-query" || strings.HasPrefix(command, "rpm -q"), h.refuse:
		return nil, errHost
	}
	h.installs = append(h.installs, filepath.Base(args[len(args)-1]))
	if strings.Contains(command, "--oldpackage") {
		h.installs = append(h.installs, "as a downgrade")
	}

	return nil, nil
}

// method is roots' install method for the niac package itself.
type method struct {
	update.Method

	name string
	host *host
	fail bool
}

func (m method) Name() string { return m.name }

func (m method) Apply(_ context.Context, path string) error {
	if m.fail {
		return errHost
	}
	m.host.installs = append(m.host.installs, filepath.Base(path))

	return nil
}

func (m method) Reapply(ctx context.Context, path string) error { return m.Apply(ctx, path) }

// mirror is a release source holding every asset but the ones named in lacks.
type mirror struct{ lacks []string }

func (m mirror) Fetch(_ context.Context, _ release.Source, _, asset, dir string) (string, error) {
	if slices.Contains(m.lacks, asset) {
		return "", errHost
	}
	path := filepath.Join(dir, asset)

	return path, os.WriteFile(path, []byte(asset), 0o600)
}

func (m mirror) Verify(_, dir, asset string) error {
	if slices.Contains(m.lacks, asset) {
		return errHost
	}
	_, err := os.Stat(filepath.Join(dir, asset))

	return err
}

const (
	niacDeb    = "niac_2.0.0_amd64.deb"
	contentDeb = "niac-content_2.0.0_all.deb"
	contentRPM = "niac-content-2.0.0-1.noarch.rpm"
)

func TestContentFollowsAnUpdate(t *testing.T) {
	for name, tt := range map[string]struct {
		format, asset string
		host          host
		lacks         []string
		want          []string
		reported      bool
	}{
		"deb": {
			format: "deb", asset: niacDeb, host: host{version: "1.0.0"}, want: []string{niacDeb, contentDeb},
		},
		"rpm": {
			format: "rpm", asset: "niac-2.0.0-1.x86_64.rpm", host: host{version: "1.0.0"},
			want: []string{"niac-2.0.0-1.x86_64.rpm", contentRPM},
		},
		"content is not installed": {format: "deb", asset: niacDeb, want: []string{niacDeb}},
		"content is there already": {
			format: "rpm", asset: "niac-2.0.0-1.x86_64.rpm", host: host{version: "2.0.0"},
			want: []string{"niac-2.0.0-1.x86_64.rpm"},
		},
		"the source has no content": {
			format: "deb", asset: niacDeb, host: host{version: "1.0.0"}, lacks: []string{contentDeb},
			want: []string{niacDeb}, reported: true,
		},
		"the package manager refuses it": {
			format: "deb", asset: niacDeb, host: host{version: "1.0.0", refuse: true},
			want: []string{niacDeb}, reported: true,
		},
		"no package install": {
			format: "macos", asset: "niac-2.0.0-darwin-arm64.pkg", host: host{version: "1.0.0"},
			want: []string{"niac-2.0.0-darwin-arm64.pkg"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			inner := method{name: tt.format, host: &tt.host}
			content := updatepolicy.NewContentUpdate(t.Context(), inner, tt.host.run)
			path, err := content.Fetcher(mirror{lacks: tt.lacks}).
				Fetch(t.Context(), nil, "v2.0.0", tt.asset, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if err = content.Method(inner).Apply(t.Context(), path); err != nil {
				t.Fatalf("the content failed niac's own update: %v", err)
			}
			if !slices.Equal(tt.host.installs, tt.want) {
				t.Errorf("installed %v, want %v", tt.host.installs, tt.want)
			}
			if reported := content.Err() != nil; reported != tt.reported {
				t.Errorf("content error = %v, want one: %v", content.Err(), tt.reported)
			}
		})
	}
}

// The rollback point is a renamed directory verified again, offline.
func TestContentFollowsARollback(t *testing.T) {
	machine := &host{version: "3.0.0"}
	inner := method{name: "rpm", host: machine}
	content := updatepolicy.NewContentUpdate(t.Context(), inner, machine.run)
	const asset = "niac-2.0.0-1.x86_64.rpm"
	fetched, kept := filepath.Join(t.TempDir(), "2.0.0"), filepath.Join(t.TempDir(), "previous")
	if err := os.Mkdir(fetched, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := content.Fetcher(mirror{}).Fetch(t.Context(), nil, "v2.0.0", asset, fetched); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(fetched, kept); err != nil {
		t.Fatal(err)
	}

	if err := content.Fetcher(mirror{}).Verify("v2.0.0", kept, asset); err != nil {
		t.Fatal(err)
	}
	if err := content.Method(inner).Reapply(t.Context(), filepath.Join(kept, asset)); err != nil {
		t.Fatal(err)
	}
	if want := []string{asset, contentRPM, "as a downgrade"}; !slices.Equal(machine.installs, want) {
		t.Errorf("installed %v, want %v", machine.installs, want)
	}

	// Kept content that no longer verifies is not installed.
	machine.installs = nil
	if err := content.Fetcher(mirror{lacks: []string{contentRPM}}).Verify("v2.0.0", kept, asset); err != nil {
		t.Fatalf("damaged content stopped niac's rollback: %v", err)
	}
	if err := content.Method(inner).Reapply(t.Context(), filepath.Join(kept, asset)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(machine.installs, []string{asset}) || content.Err() == nil {
		t.Errorf("installed %v with content error %v, want niac alone and an error", machine.installs, content.Err())
	}
}

func TestAFailedUpdateLeavesTheContentAlone(t *testing.T) {
	machine := &host{version: "1.0.0"}
	inner := method{name: "deb", host: machine, fail: true}
	content := updatepolicy.NewContentUpdate(t.Context(), inner, machine.run)
	path, err := content.Fetcher(mirror{}).Fetch(t.Context(), nil, "v2.0.0", niacDeb, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = content.Method(inner).Apply(t.Context(), path); err == nil {
		t.Fatal("niac's own failure was lost")
	}
	if len(machine.installs) != 0 {
		t.Errorf("installed %v after niac failed to install", machine.installs)
	}
}
