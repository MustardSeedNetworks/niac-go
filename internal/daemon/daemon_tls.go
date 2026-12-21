package daemon

import (
	"context"
	"errors"
)

// ErrOperatorCertPair reports a certificate without its key or a key without
// its certificate. roots httpserver serves the self-signed pair unless both
// are set, so half a pair would serve the wrong certificate.
var ErrOperatorCertPair = errors.New(
	"the operator certificate and key (--tls-cert/--tls-key, NIAC_TLS_CERT/NIAC_TLS_KEY) are set together or not at all",
)

// ReloadCertificate serves the TLS certificate files as they are now; on
// error the previous pair keeps serving. See api.Server.ReloadCertificate.
func (d *Daemon) ReloadCertificate(ctx context.Context) error {
	if d.apiServer == nil {
		return errors.New("api server not started")
	}
	return d.apiServer.ReloadCertificate(ctx)
}
