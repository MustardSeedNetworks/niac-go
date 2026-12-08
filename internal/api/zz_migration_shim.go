package api

// TEMPORARY: deleted before this branch is pushed. Lets the package build
// while call sites move to writeAPIError file by file.

import (
	"net/http"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
)

func writeError(w http.ResponseWriter, r *http.Request, status int, _ string, message string, details []apierr.Detail) {
	code := apierr.InvalidInput
	switch status {
	case 401:
		code = apierr.Unauthenticated
	case 403:
		code = apierr.PermissionDenied
	case 404:
		code = apierr.NotFound
	case 409:
		code = apierr.Conflict
	case 422:
		code = apierr.Precondition
	case 429:
		code = apierr.RateLimited
	case 500:
		code = apierr.Internal
	case 501, 503:
		code = apierr.Unavailable
	}
	writeAPIError(w, r, apierr.New(code, message, "").WithDetails(details...))
}
