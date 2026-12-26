// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"

	"github.com/MustardSeedNetworks/niac-go/internal/content"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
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
	err := apierr.DecodeJSON(w, r, dst, maxSize)
	if tooLarge, ok := errors.AsType[*http.MaxBytesError](err); ok {
		err = i18n.RefusedRequestTooLarge.
			Refuse(apierr.InvalidInput, apierr.Values{"limit": content.HumanBytes(tooLarge.Limit)}).
			WithField("body").WithCause(err)
	}
	if err != nil {
		writeAPIError(w, r, err)
		return false
	}
	return true
}

// decodeRechecked is decodeJSONStrict for a [route.Route] that sets
// SelfRecheck: it checks the caller again once the body has been read, and
// writes the refusal when they are no longer admitted.
func decodeRechecked(w http.ResponseWriter, r *http.Request, dst any, maxSize int64) bool {
	if !decodeJSONStrict(w, r, dst, maxSize) {
		return false
	}
	_, admitted := route.Recheck(w, r)
	return admitted
}
