//go:build !windows

package state

import "os"

func s3CommitObjectFile(tmpPath, objectPath string) error {
	return os.Rename(tmpPath, objectPath)
}