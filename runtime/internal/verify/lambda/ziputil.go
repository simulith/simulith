package lambda

import (
	"archive/zip"
	"bytes"
	"fmt"
)

func makeNodeZip(js string) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("index.js")
	if err != nil {
		return nil, fmt.Errorf("zip create: %w", err)
	}
	if _, err := w.Write([]byte(js)); err != nil {
		return nil, fmt.Errorf("zip write: %w", err)
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("zip close: %w", err)
	}
	return buf.Bytes(), nil
}

func makeNodeLayerZip(modulePath, moduleJS string) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(modulePath)
	if err != nil {
		return nil, fmt.Errorf("zip create: %w", err)
	}
	if _, err := w.Write([]byte(moduleJS)); err != nil {
		return nil, fmt.Errorf("zip write: %w", err)
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("zip close: %w", err)
	}
	return buf.Bytes(), nil
}
