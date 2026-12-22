package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// source is one MIB module and the publisher's document that carries it.
type source struct {
	Module string `json:"module"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	// Rewrite replaces text the compiler cannot follow with an equivalent.
	Rewrite [][2]string `json:"rewrite,omitempty"`
	// RetaggedInteger marks a module whose Unsigned32 objects were INTEGER in
	// an earlier edition that shipping agents still implement.
	RetaggedInteger bool `json:"retaggedInteger,omitempty"`
}

// module is a MIB module's own text, ready to compile.
type module struct {
	name            string
	text            string
	retaggedInteger bool
}

const (
	downloadTimeout = time.Minute
	maxDocumentSize = 8 << 20
	rfcHost         = "https://www.rfc-editor.org/"
	byteOrderMark   = "\uFEFF"
)

//go:embed sources.json
var sourcesJSON []byte

func loadSources() ([]source, error) {
	var sources []source
	if err := json.Unmarshal(sourcesJSON, &sources); err != nil {
		return nil, fmt.Errorf("parse sources.json: %w", err)
	}

	return sources, nil
}

func fetchModules(ctx context.Context, sources []source, cache string) ([]module, error) {
	documents := map[string]string{}
	modules := make([]module, 0, len(sources))
	for _, wanted := range sources {
		document, fetched := documents[wanted.URL]
		if !fetched {
			content, err := fetchDocument(ctx, wanted, cache)
			if err != nil {
				return nil, err
			}
			document = strings.ReplaceAll(strings.TrimPrefix(string(content), byteOrderMark), "\r\n", "\n")
			documents[wanted.URL] = document
		}

		text := document
		if strings.HasPrefix(wanted.URL, rfcHost) {
			var err error
			if text, err = extractFromRFC(document, wanted.Module); err != nil {
				return nil, fmt.Errorf("%s: %w", wanted.URL, err)
			}
		}
		for _, change := range wanted.Rewrite {
			if !strings.Contains(text, change[0]) {
				return nil, fmt.Errorf("%s: rewrite %q matches nothing", wanted.Module, change[0])
			}
			text = strings.ReplaceAll(text, change[0], change[1])
		}
		modules = append(modules, module{
			name: wanted.Module, text: text, retaggedInteger: wanted.RetaggedInteger,
		})
	}

	return modules, nil
}

// fetchDocument returns a document whose digest matches the pin, from the
// cache when one is kept there.
func fetchDocument(ctx context.Context, wanted source, cache string) ([]byte, error) {
	cached := filepath.Join(cache, wanted.SHA256)
	if cache != "" {
		if content, err := os.ReadFile(cached); err == nil && digest(content) == wanted.SHA256 {
			return content, nil
		}
	}

	content, err := download(ctx, wanted.URL)
	if err != nil {
		return nil, err
	}
	if got := digest(content); got != wanted.SHA256 {
		return nil, fmt.Errorf("%s: sha256 is %s, sources.json pins %s", wanted.URL, got, wanted.SHA256)
	}
	if cache != "" {
		if err = os.WriteFile(cached, content, outputMode); err != nil {
			return nil, fmt.Errorf("cache %s: %w", wanted.URL, err)
		}
	}

	return content, nil
}

func download(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", url, err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, response.Status)
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, maxDocumentSize))
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", url, err)
	}

	return content, nil
}

func digest(content []byte) string {
	sum := sha256.Sum256(content)

	return hex.EncodeToString(sum[:])
}

// extractFromRFC cuts one module out of an RFC, dropping the page breaks that
// land inside it. A module can define macros, so the END that closes it is the
// one that balances its BEGIN.
func extractFromRFC(document, name string) (string, error) {
	pageFooter := regexp.MustCompile(`\[Page \d+\]\s*$`)
	pageHeader := regexp.MustCompile(`^\f?RFC \d+\s{2,}.*\d{4}\s*$`)
	begin := regexp.MustCompile(`(^|::=)\s*BEGIN\s*$`)
	end := regexp.MustCompile(`^\s*END\s*$`)
	start := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(name) + `\s+DEFINITIONS\s*::=\s*BEGIN`)

	var text strings.Builder
	depth := 0
	for line := range strings.SplitSeq(document, "\n") {
		if pageFooter.MatchString(line) || pageHeader.MatchString(line) {
			continue
		}
		if depth == 0 && !start.MatchString(line) {
			continue
		}
		text.WriteString(strings.TrimPrefix(line, "\f") + "\n")
		if begin.MatchString(line) {
			depth++
		}
		if end.MatchString(line) {
			depth--
		}
		if depth == 0 {
			return text.String(), nil
		}
	}
	if text.Len() > 0 {
		return "", errors.New("module " + name + " has no closing END")
	}

	return "", errors.New("no module " + name)
}
