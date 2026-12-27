package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/fulldisktest"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

// TestWalkFixRefusedWithoutOriginal covers #3670: a fix whose original could
// not be kept logged a warning and overwrote the only copy.
func TestWalkFixRefusedWithoutOriginal(t *testing.T) {
	fulldisktest.Run(t, func(full func(func())) {
		server, _ := newTestServer(t)
		lib, err := library.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		server.library = lib
		// The missing leading dot is what the fix repairs.
		const broken = "1.3.6.1.2.1.1.1.0 = STRING: router\n"
		if err = lib.WriteFile(library.KindWalks, "router.walk", []byte(broken)); err != nil {
			t.Fatal(err)
		}
		walk := filepath.Join(lib.SubDir(library.KindWalks), "router.walk")

		fix := func() *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/walk/fix", nil)
			server.runWalkValidation(rec, req, walk, true)
			return rec
		}
		content := func() string {
			data, readErr := os.ReadFile(walk)
			if readErr != nil {
				t.Fatal(readErr)
			}
			return string(data)
		}

		var rec *httptest.ResponseRecorder
		full(func() { rec = fix() })
		if rec.Code < http.StatusBadRequest || !strings.Contains(rec.Body.String(), "left unchanged") {
			t.Errorf("fix on a full disk = %d %s, want a refusal", rec.Code, rec.Body)
		}
		if content() != broken || lib.HasOriginal(library.KindWalks, "router.walk") {
			t.Errorf("walk = %q, original kept = %v after a refused fix",
				content(), lib.HasOriginal(library.KindWalks, "router.walk"))
		}

		if rec = fix(); rec.Code != http.StatusOK {
			t.Fatalf("fix = %d %s", rec.Code, rec.Body)
		}
		if content() == broken || !lib.HasOriginal(library.KindWalks, "router.walk") {
			t.Errorf("walk = %q, want it fixed with the original kept", content())
		}
	})
}
