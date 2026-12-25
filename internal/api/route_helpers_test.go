package api

import (
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"
)

// throughRegistrar serves h as the only route of a registrar built with niac's
// error envelope, so a handler test gets the same method gate and panic
// recovery the daemon applies. Empty methods leaves dispatch to h.
func throughRegistrar(methods []string, h http.HandlerFunc) http.HandlerFunc {
	reg := route.New(route.Config{Error: errorFunc, MaxBodyBytes: MaxRequestBodySize})
	reg.Register(route.Route{Path: "/", Handler: h, Methods: methods})
	return reg.Handler().ServeHTTP
}

// admitted is h behind a sign-in check that lets everyone through, for a test
// that calls a handler which checks its caller itself.
func admitted(h http.HandlerFunc) http.HandlerFunc {
	pass := func(next http.Handler) http.Handler { return next }
	reg := route.New(route.Config{Error: errorFunc, MaxBodyBytes: MaxRequestBodySize, Auth: pass, AuthAgain: pass})
	reg.Register(route.Route{
		Path: "/", Handler: h, Auth: true, SelfRecheck: true, MaxBodyBytes: MaxLibraryInstallBodySize,
	})
	return reg.Handler().ServeHTTP
}
