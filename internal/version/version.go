// Package version provides build-time version information for NIAC.
//
// Values are populated in this order of precedence:
//  1. -ldflags injected at build time (canonical for releases)
//  2. runtime/debug.ReadBuildInfo() VCS settings (modules built locally)
//  3. Compile-time defaults ("dev" / "unknown")
//
// ldflags example:
//
//	go build -ldflags "-X github.com/MustardSeedNetworks/niac-go/internal/version.Version=v1.2.3"
package version

import (
	"github.com/MustardSeedNetworks/roots/pkg/buildinfo"
	"github.com/MustardSeedNetworks/roots/pkg/fleet"
)

// These variables are set via ldflags at build time. Names match the
// canonical contract shared with sibling projects (seed, stem).
//
//nolint:gochecknoglobals // Build metadata injected via ldflags.
var (
	Version     string // -X .../internal/version.Version=v1.2.3
	Commit      string // -X .../internal/version.Commit=abc1234
	BuildTime   string // -X .../internal/version.BuildTime=2025-01-10T12:00:00Z
	UIBuildHash string // -X .../internal/version.UIBuildHash=<md5 of internal/api/ui>
)

// Build is the running binary's build metadata: the ldflags values, with what
// they left empty filled from the Go toolchain.
func Build() buildinfo.Info {
	return buildinfo.Info{
		Product:     fleet.NIAC,
		Version:     Version,
		Commit:      Commit,
		BuildTime:   BuildTime,
		UIBuildHash: UIBuildHash,
	}.Resolve()
}

// GetVersion returns the semantic version.
func GetVersion() string { return Build().Version }

// GetCommit returns the git commit hash (short form).
func GetCommit() string { return Build().Commit }

// GetBuildTime returns the build timestamp.
func GetBuildTime() string { return Build().BuildTime }

// GetReleaseTrain returns the calendar release train in YYYY.MM format.
func GetReleaseTrain() string { return buildinfo.ReleaseTrain(Build().BuildTime) }

// GetUIBuildHash returns the md5 hash of the embedded UI assets, or "unknown"
// when not injected via -ldflags at build time.
func GetUIBuildHash() string { return Build().UIBuildHash }

// Info returns all version information as a JSON-ready map.
func Info() map[string]string {
	b := Build()
	return map[string]string{
		"version":      b.Version,
		"commit":       b.Commit,
		"buildTime":    b.BuildTime,
		"releaseTrain": buildinfo.ReleaseTrain(b.BuildTime),
		"uiBuildHash":  b.UIBuildHash,
	}
}
