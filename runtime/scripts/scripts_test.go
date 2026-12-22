package scripts_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func scriptsDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Dir(file)
}

func TestCIVerifySmokeDockerScript_exists(t *testing.T) {
	t.Parallel()

	path := filepath.Join(scriptsDir(t), "ci-verify-smoke-docker.sh")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read script: %v", err)
	}
	body := string(data)
	for _, want := range []string{
		"docker compose",
		"VERIFY_SERVICES",
		"run_verify dynamodb verify-docker-dynamodb.json --skip-aws",
		"verify-docker-dynamodb.json",
		"COMPOSE_MODE",
		"ci-verify-services.sh",
		"replay_recorded_fixtures",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("script missing %q", want)
		}
	}
}

func TestExternalBenchmarkCatalog_threePinnedRepos(t *testing.T) {
	t.Parallel()

	path := filepath.Join(scriptsDir(t), "..", "benchmarks", "external", "catalog.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read catalog: %v", err)
	}
	var catalog struct {
		Version int `json:"version"`
		Repos   []struct {
			ID      string            `json:"id"`
			URL     string            `json:"url"`
			SHA     string            `json:"sha"`
			Service string            `json:"service"`
			Setup   []string          `json:"setup"`
			Test    []string          `json:"test"`
			Env     map[string]string `json:"env"`
		} `json:"repos"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil {
		t.Fatalf("catalog json: %v", err)
	}
	if catalog.Version != 1 {
		t.Fatalf("version = %d, want 1", catalog.Version)
	}
	if len(catalog.Repos) != 3 {
		t.Fatalf("repos = %d, want 3", len(catalog.Repos))
	}

	urlRe := regexp.MustCompile(`^https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(?:\.git)?$`)
	shaRe := regexp.MustCompile(`^[0-9a-f]{40}$`)
	wantServices := map[string]bool{"dynamodb": false, "sqs": false, "s3": false}
	ids := map[string]bool{}
	for _, repo := range catalog.Repos {
		if repo.ID == "" || ids[repo.ID] {
			t.Fatalf("duplicate or empty id %q", repo.ID)
		}
		ids[repo.ID] = true
		if !urlRe.MatchString(repo.URL) || strings.Contains(strings.ToLower(repo.URL), "github.com/simulith/") {
			t.Fatalf("%s: url %q is not a non-simulith GitHub repository", repo.ID, repo.URL)
		}
		if !shaRe.MatchString(repo.SHA) {
			t.Fatalf("%s: sha %q is not a full commit", repo.ID, repo.SHA)
		}
		if _, ok := wantServices[repo.Service]; !ok {
			t.Fatalf("%s: service %q", repo.ID, repo.Service)
		}
		wantServices[repo.Service] = true
		if len(repo.Setup) == 0 || len(repo.Test) == 0 {
			t.Fatalf("%s: setup and test argv are required", repo.ID)
		}
	}
	for service, seen := range wantServices {
		if !seen {
			t.Fatalf("catalog missing service %s", service)
		}
	}
}

func TestTop10BenchmarkCatalog_validSchema(t *testing.T) {
	t.Parallel()

	path := filepath.Join(scriptsDir(t), "..", "benchmarks", "top10", "catalog.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read top10 catalog: %v", err)
	}
	var catalog struct {
		Version int `json:"version"`
		Repos   []struct {
			ID       string            `json:"id"`
			Name     string            `json:"name"`
			URL      string            `json:"url"`
			SHA      string            `json:"sha"`
			Service  string            `json:"service"`
			Category string            `json:"category"`
			Runtime  string            `json:"runtime"`
			Setup    []string          `json:"setup"`
			Test     []string          `json:"test"`
			Env      map[string]string `json:"env"`
		} `json:"repos"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil {
		t.Fatalf("catalog json: %v", err)
	}
	if catalog.Version != 1 {
		t.Fatalf("version = %d, want 1", catalog.Version)
	}
	if len(catalog.Repos) != 10 {
		t.Fatalf("repos = %d, want 10", len(catalog.Repos))
	}

	urlRe := regexp.MustCompile(`^https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(?:\.git)?$`)
	shaRe := regexp.MustCompile(`^[0-9a-f]{40}$`)
	ids := map[string]bool{}
	for _, repo := range catalog.Repos {
		if repo.ID == "" || ids[repo.ID] {
			t.Fatalf("duplicate or empty id %q", repo.ID)
		}
		ids[repo.ID] = true
		if !urlRe.MatchString(repo.URL) || strings.Contains(strings.ToLower(repo.URL), "github.com/simulith/") {
			t.Fatalf("%s: url %q is not a non-simulith GitHub repository", repo.ID, repo.URL)
		}
		if !shaRe.MatchString(repo.SHA) {
			t.Fatalf("%s: sha %q is not a full commit", repo.ID, repo.SHA)
		}
		if repo.Service == "" || repo.Category == "" {
			t.Fatalf("%s: service and category are required", repo.ID)
		}
		if len(repo.Setup) == 0 || len(repo.Test) == 0 {
			t.Fatalf("%s: setup and test argv are required", repo.ID)
		}
	}
}
