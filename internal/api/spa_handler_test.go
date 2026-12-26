package api

import (
	"mime"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestSPAHandlerServesIndexForRoutesAndRefusesMissingAssets(t *testing.T) {
	t.Parallel()

	files := fstest.MapFS{
		"ui/index.html":                {Data: []byte("<!doctype html><title>NIAC</title>")},
		"ui/assets/DevicesPage-new.js": {Data: []byte("export const DevicesPage = 1;")},
	}
	handler := spaHandler(files)

	tests := []struct {
		name        string
		path        string
		wantStatus  int
		wantType    string
		wantCaching string
	}{
		{
			"client route gets the index",
			"/devices",
			http.StatusOK,
			"text/html; charset=utf-8",
			"no-cache, no-store, must-revalidate",
		},
		{"root gets the index", "/", http.StatusOK, "text/html; charset=utf-8", "no-cache, no-store, must-revalidate"},
		{
			"current chunk is served",
			"/assets/DevicesPage-new.js",
			http.StatusOK,
			// Windows keeps its own name for the type in the registry.
			mime.TypeByExtension(".js"),
			"public, max-age=31536000, immutable",
		},
		// The chunk a tab opened before an upgrade asks for.
		{
			"chunk from an earlier build is a 404",
			"/assets/DevicesPage-old.js",
			http.StatusNotFound,
			"text/plain; charset=utf-8",
			"",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			handler(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))

			if rec.Code != tc.wantStatus {
				t.Fatalf("GET %s: status = %d, want %d", tc.path, rec.Code, tc.wantStatus)
			}
			if got := rec.Header().Get("Content-Type"); got != tc.wantType {
				t.Errorf("GET %s: Content-Type = %q, want %q", tc.path, got, tc.wantType)
			}
			if got := rec.Header().Get("Cache-Control"); got != tc.wantCaching {
				t.Errorf("GET %s: Cache-Control = %q, want %q", tc.path, got, tc.wantCaching)
			}
		})
	}
}
