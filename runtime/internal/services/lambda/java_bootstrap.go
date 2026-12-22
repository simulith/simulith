package lambda

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed javabootstrap/out/*
var javaBootstrapClasses embed.FS

func parseJavaHandler(handler string) (className, methodName string, err error) {
	handler = strings.TrimSpace(handler)
	if handler == "" {
		return "", "", fmt.Errorf("handler is empty")
	}
	parts := strings.Split(handler, "::")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("invalid Java handler format %q (expected ClassName::methodName)", handler)
	}
	return parts[0], parts[1], nil
}

func materializeJavaBootstrap(destDir string) error {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	return fs.WalkDir(javaBootstrapClasses, "javabootstrap/out", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := javaBootstrapClasses.ReadFile(path)
		if err != nil {
			return err
		}
		base := filepath.Base(path)
		outPath := filepath.Join(destDir, base)
		return os.WriteFile(outPath, data, 0o644)
	})
}

func buildJavaClasspath(workDir, bootstrapDir string) string {
	sep := string(os.PathListSeparator)
	parts := []string{workDir, bootstrapDir}
	if lib := filepath.Join(workDir, "java", "lib"); dirExists(lib) {
		entries, _ := os.ReadDir(lib)
		for _, ent := range entries {
			if ent.IsDir() {
				parts = append(parts, filepath.Join(lib, ent.Name()))
				continue
			}
			if strings.HasSuffix(strings.ToLower(ent.Name()), ".jar") {
				parts = append(parts, filepath.Join(lib, ent.Name()))
			}
		}
	}
	return strings.Join(parts, sep)
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
