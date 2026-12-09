package api

import (
	"net/http"

	frl "github.com/MustardSeedNetworks/foundation/pkg/ratelimit"
)

// TrustedProxiesEnv names the environment variable carrying the trusted-proxy
// list, comma separated addresses or CIDRs (for example
// "10.0.0.0/24,192.168.7.5"). Unset — the default — means loopback is the
// only trusted hop.
const TrustedProxiesEnv = "NIAC_TRUSTED_PROXIES"

// loopbackProxies is niac's standing trust: the single-host reverse-proxy
// deployment. foundation trusts nothing implicitly, so the policy lives here.
const loopbackProxies = "127.0.0.0/8,::1"

// ParseTrustedProxies parses the operator's list on top of loopback.
//
// A malformed entry, or a prefix covering every address ("0.0.0.0/0",
// "::/0"), is refused: trusting every peer makes X-Forwarded-For spoofable by
// any client (#2174). An empty list leaves loopback as the only trusted hop.
func ParseTrustedProxies(list string) (frl.TrustedProxies, error) {
	if list == "" {
		return frl.ParseTrustedProxies(loopbackProxies)
	}

	return frl.ParseTrustedProxies(loopbackProxies + "," + list)
}

// clientIP returns the client address that security decisions are keyed on:
// the per-IP rate-limit buckets and the addresses the authz denials log. It
// is the TCP peer, or the address a trusted hop forwarded for; see
// [frl.TrustedProxies.ClientIP]. Before #2174 every RFC 1918 peer was
// trusted, so varying the header per request minted a fresh bucket each time.
func (s *Server) clientIP(r *http.Request) string {
	return s.cfg.TrustedProxies.ClientIP(r)
}
