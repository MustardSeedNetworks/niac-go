// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/foundation/pkg/authlog"
)

// loopbackHostGuard rejects requests to a loopback-bound daemon whose Host
// header is not one of the daemon's own loopback names on the port it bound.
//
// DNS rebinding turns a browser into a client of a loopback service: a page on
// attacker.example re-resolves its name to 127.0.0.1 and talks to the daemon
// with the browser's same-origin rights. Every API route needs a session or a
// token, and the session cookie is bound to the daemon's own host name, but the
// public setup, login and recovery routes would still answer. The rebound
// requests carry the attacker's name in Host, so they are refused before any
// route runs. A daemon bound to a routable address is reached by whatever name
// the operator uses, so the guard applies to loopback binds only.
func (s *Server) loopbackHostGuard(next http.Handler, bound net.IP, port int) http.Handler {
	allowed := map[string]bool{
		"localhost":               true,
		"127.0.0.1":               true,
		net.IPv6loopback.String(): true,
		bound.String():            true,
	}
	wantPort := strconv.Itoa(port)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, hostPort, err := net.SplitHostPort(r.Host)
		if err != nil || hostPort != wantPort || !allowed[strings.ToLower(host)] {
			authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonHost, s.clientIP(r), "")
			http.Error(w, "invalid Host header", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
