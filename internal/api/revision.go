package api

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
)

// anyRevision in If-Match replaces whatever is saved: for a script that means
// to, and for a saved document that can no longer be read.
const anyRevision = "*"

// revisionOf identifies one version of a saved document by its content.
func revisionOf(content []byte) string {
	sum := sha256.Sum256(content)

	return hex.EncodeToString(sum[:])
}

func quoteETag(revision string) string {
	return `"` + revision + `"`
}

// requireIfMatch reads the revision of what a change was made against, so a
// save made from an old copy is refused and not written over a newer one.
func requireIfMatch(w http.ResponseWriter, r *http.Request, what string) (string, bool) {
	raw := strings.TrimSpace(r.Header.Get("If-Match"))
	if raw == "" {
		writeAPIError(w, r, apierr.Invalid("revision",
			"This change needs the "+what+" revision it was made against, and the If-Match header is missing.",
			"Reload the "+what+" and send its ETag in If-Match."))
		return "", false
	}
	if len(raw) < 3 || raw[0] != '"' || raw[len(raw)-1] != '"' || strings.Contains(raw[1:len(raw)-1], `"`) {
		writeAPIError(w, r, apierr.Invalid("revision",
			"The If-Match header must hold exactly one quoted strong ETag.",
			"Send the "+what+"'s ETag unchanged, including its quotes."))
		return "", false
	}

	return raw[1 : len(raw)-1], true
}

// requireIfMatchOrAny is requireIfMatch for a document that always exists,
// where If-Match: * is a deliberate overwrite.
func requireIfMatchOrAny(w http.ResponseWriter, r *http.Request, what string) (string, bool) {
	if strings.TrimSpace(r.Header.Get("If-Match")) == anyRevision {
		return anyRevision, true
	}

	return requireIfMatch(w, r, what)
}

// staleSave refuses a save made from an old copy.
func staleSave(what string) *apierr.Error {
	return apierr.New(apierr.Conflict,
		"Someone else changed the "+what+" after you loaded it, so your save was not applied.",
		"Reload the "+what+" to see the current version, then make your change again.")
}
