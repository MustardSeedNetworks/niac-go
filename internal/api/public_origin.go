// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"fmt"
	"os"

	"github.com/MustardSeedNetworks/roots/pkg/passkey"
)

// PublicOriginEnv names the environment variable that sets the public origin
// when --public-origin is not given.
const PublicOriginEnv = "NIAC_PUBLIC_ORIGIN"

// passkeyDisplayName names NIAC in the operator's passkey prompt.
const passkeyDisplayName = "NIAC"

// ResolvePublicOrigin returns the HTTPS origin operators browse to: flag, else
// NIAC_PUBLIC_ORIGIN, else empty, which means https://localhost on the bound
// port. Passkeys are bound to it, so an origin they cannot use stops the
// daemon rather than starting with them silently off.
func ResolvePublicOrigin(flag string) (string, error) {
	origin := flag
	if origin == "" {
		origin = os.Getenv(PublicOriginEnv)
	}
	if origin == "" {
		return "", nil
	}
	if _, err := passkey.New(passkey.ConfigFor(origin, 0, passkeyDisplayName)); err != nil {
		return "", fmt.Errorf("public origin %q (--public-origin or %s) must be the HTTPS address operators "+
			"browse to, with a DNS name rather than an IP address and no path, such as "+
			"https://niac.example.com:8445: %w", origin, PublicOriginEnv, err)
	}
	return origin, nil
}
