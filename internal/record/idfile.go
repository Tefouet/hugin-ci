package record

import (
	"os"
	"path/filepath"
)

// WriteIDFile atomically publishes a run or scan ID in a private file.
func WriteIDFile(path, id string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".hugin-id-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(id + "\n")
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
