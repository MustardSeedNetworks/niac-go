// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
)

// decodeJSONStrict reads exactly one JSON value from r.Body into dst through
// roots' apierr.DecodeJSON: at most maxSize bytes, no field dst does not
// declare, nothing after the value. On a failure it answers the invalid_input
// refusal (writeAPIError, which logs the cause) and returns false; the caller
// returns immediately.
//
// Most handlers pass MaxRequestBodySize; specialized endpoints (bulk import)
// pass a larger cap. Never pass a magic number.
func decodeJSONStrict(w http.ResponseWriter, r *http.Request, dst any, maxSize int64) bool {
	if err := apierr.DecodeJSON(w, r, dst, maxSize); err != nil {
		writeAPIError(w, r, err)
		return false
	}
	return true
}
