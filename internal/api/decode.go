// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/content"
)

// decodeJSONStrict reads and validates JSON from r.Body into dst. It applies
// [http.MaxBytesReader] to cap memory, DisallowUnknownFields to reject typoed
// keys, and rejects trailing data after the JSON object.
//
// On any decode failure it answers an invalid_input refusal naming the body
// (writeAPIError, which logs the cause) and returns false; the caller should
// return immediately. On success it returns true and dst is
// populated.
//
// Pass maxSize as a per-call-site limit. Most handlers should pass
// MaxRequestBodySize; specialized endpoints (e.g., bulk-import) may want a
// larger cap. Never pass a magic number.
//
// Mirrors the pattern in seed/internal/api/decode.go and
// stem/internal/api/decode.go (Zod-replacement parity issue #718).
func decodeJSONStrict(w http.ResponseWriter, r *http.Request, dst any, maxSize int64) bool {
	return decodeJSONStrictWith(w, r, dst, maxSize)
}

// decodeJSONStrictWith is the variant of decodeJSONStrict that carries extra
// structured log fields into the logged cause on decode failure. Use for handlers
// where preserving an audit-log breadcrumb matters (e.g., client_ip, device_id,
// session_id).
func decodeJSONStrictWith(
	w http.ResponseWriter,
	r *http.Request,
	dst any,
	maxSize int64,
	extraAttrs ...any,
) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxSize)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeAPIError(w, r, apierr.Wrap(
				errWithAttrs(err, extraAttrs),
				apierr.InvalidInput,
				fmt.Sprintf(
					"The request body is larger than the %s this endpoint accepts.",
					content.HumanBytes(maxSize),
				),
				"Send a smaller body; split a large file into several uploads.",
			).WithField("body"))
			return false
		}
		message := "The request body is not valid JSON for this endpoint."
		if field, unknown := strings.CutPrefix(err.Error(), "json: unknown field "); unknown {
			message = "The request body has a field this endpoint does not accept: " + field + "."
		}
		// The parser's other text stays in the log: it quotes the body back.
		writeAPIError(w, r, apierr.Wrap(errWithAttrs(err, extraAttrs), apierr.InvalidInput, message,
			"Check the body against the API reference (docs/REST_API.md); unknown fields are refused.").
			WithField("body"))
		return false
	}

	// Reject "smuggled" data after the top-level JSON object — multiple
	// concatenated payloads, trailing garbage, etc.
	if decoder.More() {
		writeAPIError(w, r, apierr.Wrap(errWithAttrs(errTrailingJSON, extraAttrs), apierr.InvalidInput,
			"The request body has data after its JSON object.", "Send exactly one JSON object.").WithField("body"))
		return false
	}

	return true
}

var errTrailingJSON = errors.New("unexpected trailing data after JSON object")

// errWithAttrs adds a handler's audit breadcrumbs (client_ip, device_id,
// session_id) to the cause the refusal logs.
func errWithAttrs(err error, attrs []any) error {
	if len(attrs) == 0 {
		return err
	}
	return fmt.Errorf("%w %v", err, attrs)
}
