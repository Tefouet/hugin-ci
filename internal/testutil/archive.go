package testutil

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"testing"
)

// Entry is one file in a test archive. Typeflag and Linkname apply to tar
// only; a zero Typeflag is a regular file.
type Entry struct {
	Name     string
	Data     []byte
	Typeflag byte
	Linkname string
}

// TarGz builds a gzipped tar holding entries, in order, mode 0755.
func TarGz(t testing.TB, entries ...Entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		tf := e.Typeflag
		if tf == 0 {
			tf = tar.TypeReg
		}
		hdr := &tar.Header{Name: e.Name, Mode: 0o755, Typeflag: tf, Linkname: e.Linkname}
		if tf == tar.TypeReg {
			hdr.Size = int64(len(e.Data))
		}
		must(t, tw.WriteHeader(hdr))
		if tf == tar.TypeReg {
			_, err := tw.Write(e.Data)
			must(t, err)
		}
	}
	must(t, tw.Close())
	must(t, gz.Close())
	return buf.Bytes()
}

// Zip builds a zip holding entries, in order.
func Zip(t testing.TB, entries ...Entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.Create(e.Name)
		must(t, err)
		_, err = w.Write(e.Data)
		must(t, err)
	}
	must(t, zw.Close())
	return buf.Bytes()
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
