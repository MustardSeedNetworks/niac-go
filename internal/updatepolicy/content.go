// SPDX-License-Identifier: BUSL-1.1

package updatepolicy

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/release"
	"github.com/MustardSeedNetworks/roots/pkg/update"
)

// contentPackage is the device packs' own package. Each release ships it at the
// release's version, as a .deb and an .rpm.
const contentPackage = "niac-content"

// contentDir holds a release's content package inside the directory roots keeps
// that release's artifact in, so both go into the rollback point together.
const contentDir = "content"

// FollowWithContent makes an installed niac-content package follow u's update of
// niac. The function it returns says what kept the content from following.
func FollowWithContent(ctx context.Context, u *update.Updater) func() error {
	content := NewContentUpdate(ctx, u.Method, update.ExecRunner)
	u.Verifier, u.Method = content.Fetcher(u.Verifier), content.Method(u.Method)

	return content.Err
}

// ContentUpdate carries the niac-content package along with an update of niac.
// It wraps the two parts of a [update.Updater] that touch a release: the
// Fetcher also downloads and verifies the content package, and the Method also
// installs it, before the service starts and adopts it into the library.
//
// Content never decides whether niac is updated. A package that cannot be
// fetched, verified or installed leaves the installed content as it was, and
// Err reports it.
type ContentUpdate struct {
	run      update.Runner
	packager contentPackager
	failures []error
}

// NewContentUpdate returns nil where there is no content to carry: method is
// not a package install, or niac-content is not installed.
func NewContentUpdate(ctx context.Context, method update.Method, run update.Runner) *ContentUpdate {
	packager, packaged := contentPackagers()[method.Name()]
	if !packaged {
		return nil
	}
	c := &ContentUpdate{run: run, packager: packager}
	if c.installed(ctx) == "" {
		return nil
	}

	return c
}

// Err is what kept the content from following niac, or nil.
func (c *ContentUpdate) Err() error {
	if c == nil || len(c.failures) == 0 {
		return nil
	}

	return fmt.Errorf("the %s package was not updated: %w", contentPackage, errors.Join(c.failures...))
}

// Fetcher returns inner with the content package's download added.
func (c *ContentUpdate) Fetcher(inner update.Fetcher) update.Fetcher {
	if c == nil {
		return inner
	}

	return contentFetcher{Fetcher: inner, content: c}
}

// Method returns inner with the content package's install added.
func (c *ContentUpdate) Method(inner update.Method) update.Method {
	if c == nil {
		return inner
	}

	return contentMethod{Method: inner, content: c}
}

type contentFetcher struct {
	update.Fetcher

	content *ContentUpdate
}

func (f contentFetcher) Fetch(ctx context.Context, src release.Source, tag, asset, dir string) (string, error) {
	path, err := f.Fetcher.Fetch(ctx, src, tag, asset, dir)
	if err != nil {
		return "", err
	}
	into := filepath.Join(dir, contentDir)
	if err = os.Mkdir(into, 0o700); err == nil {
		_, err = f.Fetcher.Fetch(ctx, src, tag, f.content.packager.asset(tag), into)
	}
	if err != nil {
		f.content.drop(into, fmt.Errorf("fetch %s: %w", tag, err))
	}

	return path, nil
}

// Verify checks a kept release again, offline. Kept content that no longer
// verifies is dropped, so the install passes over it.
func (f contentFetcher) Verify(tag, dir, asset string) error {
	if err := f.Fetcher.Verify(tag, dir, asset); err != nil {
		return err
	}
	into := filepath.Join(dir, contentDir)
	if _, err := os.Lstat(into); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err := f.Fetcher.Verify(tag, into, f.content.packager.asset(tag)); err != nil {
		f.content.drop(into, fmt.Errorf("verify %s: %w", tag, err))
	}

	return nil
}

type contentMethod struct {
	update.Method

	content *ContentUpdate
}

func (m contentMethod) Apply(ctx context.Context, path string) error {
	if err := m.Method.Apply(ctx, path); err != nil {
		return err
	}
	m.content.install(ctx, path, m.content.packager.upgrade)

	return nil
}

func (m contentMethod) Reapply(ctx context.Context, path string) error {
	if err := m.Method.Reapply(ctx, path); err != nil {
		return err
	}
	m.content.install(ctx, path, m.content.packager.downgrade)

	return nil
}

// install installs the content package kept beside niac's at path. The package
// managers replace a package whole or leave the old one in place.
func (c *ContentUpdate) install(ctx context.Context, path string, command []string) {
	packages, err := filepath.Glob(filepath.Join(filepath.Dir(path), contentDir, contentPackage+"*"+c.packager.suffix))
	if err != nil || len(packages) != 1 {
		return // Fetch or Verify has reported why it is not there.
	}
	// rpm refuses to install the version that is there.
	if version := c.installed(ctx); c.packager.asset(version) == filepath.Base(packages[0]) {
		return
	}
	if _, err = c.run(ctx, command[0], append(command[1:len(command):len(command)], packages[0])...); err != nil {
		c.failures = append(c.failures, err)
	}
}

func (c *ContentUpdate) drop(dir string, why error) {
	c.failures = append(c.failures, errors.Join(why, os.RemoveAll(dir)))
}

// installed is the installed content package's version, or empty.
func (c *ContentUpdate) installed(ctx context.Context) string {
	out, err := c.run(ctx, c.packager.query[0], c.packager.query[1:]...)
	if err != nil {
		return ""
	}

	return c.packager.version(strings.TrimSpace(string(out)))
}

// contentPackager is how one package format names, installs and reports the
// content package.
type contentPackager struct {
	suffix    string
	asset     func(tag string) string
	query     []string
	version   func(answer string) string
	upgrade   []string
	downgrade []string
}

// contentPackagers is keyed by the roots install method's name.
func contentPackagers() map[string]contentPackager {
	dpkg := []string{"env", "DEBIAN_FRONTEND=noninteractive", "dpkg", "-i"}

	return map[string]contentPackager{
		"deb": {
			suffix: "_all.deb",
			asset: func(tag string) string {
				return contentPackage + "_" + strings.TrimPrefix(tag, "v") + "_all.deb"
			},
			// A removed package whose configuration stayed still has a version.
			query: []string{"dpkg-query", "-W", "-f", "${db:Status-Status} ${Version}", contentPackage},
			version: func(answer string) string {
				if version, installed := strings.CutPrefix(answer, "installed "); installed {
					return version
				}
				return ""
			},
			upgrade:   dpkg,
			downgrade: dpkg,
		},
		"rpm": {
			suffix: ".noarch.rpm",
			asset: func(tag string) string {
				return contentPackage + "-" + strings.TrimPrefix(tag, "v") + "-1.noarch.rpm"
			},
			query:     []string{"rpm", "-q", "--qf", "%{VERSION}", contentPackage},
			version:   func(answer string) string { return answer },
			upgrade:   []string{"rpm", "-U"},
			downgrade: []string{"rpm", "-U", "--oldpackage"},
		},
	}
}
