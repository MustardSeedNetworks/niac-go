package api

import (
	"bytes"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const indexHTML = "index.html"

func (s *Server) serveSPA() http.HandlerFunc {
	return spaHandler(uiFS)
}

// spaHandler serves the embedded UI from files. A route the client router
// owns (/devices, /settings) gets index.html; a missing hashed asset gets a
// 404, never index.html. A tab still running the build before an upgrade asks
// for chunks that build named, and answering those with HTML made the browser
// fail the module load with an error that never said the files were gone.
func spaHandler(files fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)

			return
		}

		requestPath := strings.TrimPrefix(r.URL.Path, "/")
		if requestPath == "" || strings.HasSuffix(r.URL.Path, "/") {
			requestPath = indexHTML
		}

		if strings.Contains(requestPath, "..") {
			http.NotFound(w, r)

			return
		}

		servedPath, data, ok := readSPAFile(files, requestPath)
		if !ok {
			http.NotFound(w, r)

			return
		}

		setSPAHeaders(w.Header(), servedPath)
		http.ServeContent(w, r, servedPath, time.Time{}, bytes.NewReader(data))
	}
}

// readSPAFile returns the file to serve for requestPath and the path it was
// read from: the file itself, or index.html for a client route. A missing
// asset has no fallback.
func readSPAFile(files fs.FS, requestPath string) (string, []byte, bool) {
	data, err := fs.ReadFile(files, path.Join("ui", requestPath))
	if err == nil {
		return requestPath, data, true
	}

	if strings.HasPrefix(requestPath, "assets/") {
		return "", nil, false
	}

	data, err = fs.ReadFile(files, path.Join("ui", indexHTML))
	if err != nil {
		return "", nil, false
	}

	return indexHTML, data, true
}

func setSPAHeaders(header http.Header, servedPath string) {
	if ctype := mime.TypeByExtension(filepath.Ext(servedPath)); ctype != "" {
		header.Set("Content-Type", ctype)
	} else if strings.HasSuffix(servedPath, ".js") {
		header.Set("Content-Type", "application/javascript")
	} else if strings.HasSuffix(servedPath, ".css") {
		header.Set("Content-Type", "text/css")
	}

	// Cache headers: hashed assets get long-lived cache, index.html is never cached.
	if servedPath == indexHTML {
		header.Set("Cache-Control", "no-cache, no-store, must-revalidate")
	} else if strings.HasPrefix(servedPath, "assets/") {
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
	}
}
