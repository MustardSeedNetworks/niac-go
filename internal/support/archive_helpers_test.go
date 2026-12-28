package support_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"testing"
)

// member is one entry of a crafted archive.
type member struct {
	name     string
	body     string
	typeflag byte
	linkname string
}

// craftArchive builds a backup of this version with the given members, so a
// test can hand Restore what no honest Backup would produce.
func craftArchive(t *testing.T, members ...member) []byte {
	t.Helper()
	return bareArchive(t, append([]member{{name: "backup.json", body: "{\n  \"format\": 1\n}\n"}}, members...)...)
}

// bareArchive builds a gzipped tar holding exactly the given members.
func bareArchive(t *testing.T, members ...member) []byte {
	t.Helper()

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, m := range members {
		header := &tar.Header{
			Name:     m.name,
			Mode:     0o644,
			Size:     int64(len(m.body)),
			Typeflag: m.typeflag,
			Linkname: m.linkname,
		}
		if header.Typeflag == 0 {
			header.Typeflag = tar.TypeReg
		}
		if header.Typeflag != tar.TypeReg {
			header.Size = 0
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatalf("write header %s: %v", m.name, err)
		}
		if _, err := tw.Write([]byte(m.body)); err != nil {
			t.Fatalf("write body %s: %v", m.name, err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	return buf.Bytes()
}
