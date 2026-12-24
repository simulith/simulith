package state

import (
	"os"
	"path/filepath"
)

// s3StageObjectFile writes body to a temp file in the destination directory.
// Call s3CommitObjectFile after metadata is committed, then remove stale paths.
func s3StageObjectFile(objectPath string, body []byte) (tmpPath string, err error) {
	dir := filepath.Dir(objectPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, ".s3obj-*")
	if err != nil {
		return "", err
	}
	tmpPath = f.Name()
	if _, err := f.Write(body); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := f.Chmod(0o644); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return tmpPath, nil
}

func s3CommitObjectFile(tmpPath, objectPath string) error {
	if err := os.Rename(tmpPath, objectPath); err == nil {
		return nil
	}
	if err := os.Remove(objectPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Rename(tmpPath, objectPath)
}