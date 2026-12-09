package toolget

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Extract copies the one entry named binary from the archive at archivePath
// to dst. format is "tar.gz", "zip" or "raw" (the file itself is copied).
// It refuses names with ".." components, absolute names, and a named entry
// that is a symlink, a hard link or anything but a regular file. At most
// maxSize bytes are copied.
func Extract(format, archivePath, binary string, dst io.Writer) error {
	if format != "raw" {
		if err := checkEntryName(binary); err != nil {
			return err
		}
	}
	switch format {
	case "raw":
		f, err := os.Open(archivePath)
		if err != nil {
			return err
		}
		defer f.Close()
		return copyCapped(dst, f)
	case "tar.gz":
		return extractTarGz(archivePath, binary, dst)
	case "zip":
		return extractZip(archivePath, binary, dst)
	default:
		return fmt.Errorf("unsupported archive format %q", format)
	}
}

// checkEntryName refuses absolute names and names with a ".." component,
// with either slash as the separator.
func checkEntryName(name string) error {
	if name == "" {
		return errors.New("empty archive entry name")
	}
	slashed := strings.ReplaceAll(name, `\`, "/")
	if strings.HasPrefix(slashed, "/") || filepath.IsAbs(name) || filepath.VolumeName(name) != "" ||
		(len(slashed) >= 2 && slashed[1] == ':') {
		return fmt.Errorf("archive entry %q: absolute path refused", name)
	}
	for _, part := range strings.Split(slashed, "/") {
		if part == ".." {
			return fmt.Errorf("archive entry %q: \"..\" refused", name)
		}
	}
	return nil
}

// sameEntry compares an archive entry name with the wanted one, ignoring a
// leading "./" and backslash separators.
func sameEntry(entry, want string) bool {
	norm := func(s string) string {
		s = strings.ReplaceAll(s, `\`, "/")
		for strings.HasPrefix(s, "./") {
			s = s[2:]
		}
		return path.Clean(s)
	}
	return norm(entry) == norm(want)
}

func extractTarGz(archivePath, binary string, dst io.Writer) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("archive entry %q not found", binary)
		}
		if err != nil {
			return err
		}
		if !sameEntry(hdr.Name, binary) {
			continue
		}
		if err := checkEntryName(hdr.Name); err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeReg, tar.TypeRegA: //nolint:staticcheck // TypeRegA still appears in old archives
		case tar.TypeSymlink, tar.TypeLink:
			return fmt.Errorf("archive entry %q is a link, refused", hdr.Name)
		default:
			return fmt.Errorf("archive entry %q is not a regular file", hdr.Name)
		}
		return copyCapped(dst, tr)
	}
}

func extractZip(archivePath, binary string, dst io.Writer) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, zf := range zr.File {
		if !sameEntry(zf.Name, binary) {
			continue
		}
		if err := checkEntryName(zf.Name); err != nil {
			return err
		}
		mode := zf.Mode()
		if mode&fs.ModeSymlink != 0 {
			return fmt.Errorf("archive entry %q is a link, refused", zf.Name)
		}
		if !mode.IsRegular() {
			return fmt.Errorf("archive entry %q is not a regular file", zf.Name)
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		return copyCapped(dst, rc)
	}
	return fmt.Errorf("archive entry %q not found", binary)
}

// copyCapped copies src to dst and fails past maxSize bytes, so a
// decompression bomb cannot fill the disk before the hash check.
func copyCapped(dst io.Writer, src io.Reader) error {
	n, err := io.Copy(dst, io.LimitReader(src, maxSize+1))
	if err != nil {
		return err
	}
	if n > maxSize {
		return fmt.Errorf("extracted file larger than %d bytes", maxSize)
	}
	return nil
}
