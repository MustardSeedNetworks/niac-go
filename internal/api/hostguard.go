// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/foundation/pkg/authlog"
)

// loopbackHostGuard rejects a request that arrived on a loopback address
// unless its Host header is one of this host's loopback names on the port it
// arrived on.
//
// DNS rebinding turns a browser into a client of a loopback service: a page on
// attacker.example re-resolves its name to 127.0.0.1 and talks to the daemon
// with the browser's same-origin rights. Every API route needs a session or a
// token, and the session cookie is bound to the daemon's own host name, but the
// public setup, login and recovery routes would still answer. The rebound
// requests carry the attacker's name in Host, so they are refused before any
// route runs. The check keys on the address the connection actually reached,
// not the bind address, so a daemon bound to 0.0.0.0 is covered on its
// loopback side too; a request that arrived on a routable address is reached
// by whatever name the operator uses and passes.
func (s *Server) loopbackHostGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		local, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
		if ok && local.IP.IsLoopback() && !loopbackHost(r.Host, local) {
			authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonHost, s.clientIP(r), "")
			writeAPIError(w, r, apierr.New(
				apierr.PermissionDenied,
				"The request's Host header does not name this host, so it was refused.",
				"Open NIAC by localhost, 127.0.0.1 or [::1], not by another name pointing at loopback.",
			).WithField("Host"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// loopbackHost reports whether a Host header names this host's loopback
// interface on the port the connection reached.
func loopbackHost(hostHeader string, local *net.TCPAddr) bool {
	host, port, err := net.SplitHostPort(hostHeader)
	if err != nil || port != strconv.Itoa(local.Port) {
		return false
	}
	switch host = strings.ToLower(host); host {
	case "localhost", "127.0.0.1", net.IPv6loopback.String(), local.IP.String():
		return true
	}
	return false
}
