package lambda

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) extractFunctionLayers(ctx context.Context, fn state.LambdaFunction, workDir string) error {
	for _, arn := range fn.Layers {
		name, version, err := parseLayerArn(arn)
		if err != nil {
			return &invalidParamError{msg: err.Error()}
		}
		if _, err := h.Store.GetLayerVersion(ctx, name, version); err != nil {
			if errors.Is(err, state.ErrLayerNotFound) {
				return &invalidParamError{msg: fmt.Sprintf("Layer version not found: %s", arn)}
			}
			return err
		}
		zipPath := h.Store.LayerZipPath(name, version)
		zipBytes, err := os.ReadFile(zipPath)
		if err != nil {
			return fmt.Errorf("layer zip missing for %s", arn)
		}
		if err := extractZip(zipBytes, workDir); err != nil {
			return fmt.Errorf("extract layer %s: %w", arn, err)
		}
	}
	return nil
}

func nodeModuleEnvPaths(workDir, family string) []string {
	switch family {
	case "nodejs":
		return mergedNodeEnvPaths(workDir)
	case "python":
		return layerPythonEnvPaths(workDir)
	default:
		return nil
	}
}

func mergedNodeEnvPaths(workDir string) []string {
	var paths []string
	for _, p := range []string{
		filepath.Join(workDir, "nodejs", "node_modules"),
		filepath.Join(workDir, "node_modules"),
		"/opt/simulith/nodejs/node_modules",
		filepath.Join(os.Getenv("SIMULITH_RUNTIME_ROOT"), "nodejs", "node_modules"),
	} {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	combined := strings.Join(paths, string(os.PathListSeparator))
	if existing := os.Getenv("NODE_PATH"); existing != "" {
		combined = combined + string(os.PathListSeparator) + existing
	}
	return []string{"NODE_PATH=" + combined}
}

func layerPythonEnvPaths(workDir string) []string {
	var paths []string
	sitePackages, _ := filepath.Glob(filepath.Join(workDir, "python", "lib", "python*", "site-packages"))
	for _, p := range sitePackages {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			paths = append(paths, p)
		}
	}
	pythonRoot := filepath.Join(workDir, "python")
	if info, err := os.Stat(pythonRoot); err == nil && info.IsDir() {
		paths = append(paths, pythonRoot)
	}
	if len(paths) == 0 {
		return nil
	}
	existing := os.Getenv("PYTHONPATH")
	combined := strings.Join(paths, string(os.PathListSeparator))
	if existing != "" {
		combined = combined + string(os.PathListSeparator) + existing
	}
	return []string{"PYTHONPATH=" + combined}
}
