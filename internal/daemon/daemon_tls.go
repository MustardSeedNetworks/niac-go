package daemon

import "errors"

// ErrOperatorCertPair reports a certificate without its key or a key without
// its certificate. roots httpserver serves the self-signed pair unless both
// are set, so half a pair would serve the wrong certificate.
var ErrOperatorCertPair = errors.New(
	"the operator certificate and key (--tls-cert/--tls-key, NIAC_TLS_CERT/NIAC_TLS_KEY) are set together or not at all",
)
