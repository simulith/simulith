package opmap

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"
)

// nameRE matches a verify scenario declaration. A scenario added in scenarios*.go
// and left out of coverage.json fails TestCoverageMatchesGo.
var nameRE = regexp.MustCompile(`(?m)^[ \t]*\{name:\s*"([^"]+)"`)

type coverageFile struct {
	Sections map[string]struct {
		Packages   []string            `json:"packages"`
		Operations map[string][]string `json:"operations"`
	} `json:"sections"`
}

func TestCoverageMatchesGo(t *testing.T) {
	raw, err := os.ReadFile("coverage.json")
	if err != nil {
		t.Fatalf("read coverage.json: %v", err)
	}
	var doc coverageFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse coverage.json: %v", err)
	}

	mapped := map[string]string{}
	for section, body := range doc.Sections {
		allowed := map[string]bool{}
		for _, pkg := range body.Packages {
			allowed[pkg] = true
		}
		for op, names := range body.Operations {
			if len(names) == 0 {
				t.Errorf("%s / %s has an empty scenario list", section, op)
			}
			for _, name := range names {
				if prev, ok := mapped[name]; ok && prev != section {
					// A scenario may cover several operations. It must stay in one section.
					t.Errorf("scenario %s is in %s and %s", name, prev, section)
				}
				mapped[name] = section
			}
		}
	}

	got := map[string]string{}
	matches, err := filepath.Glob(filepath.Join("..", "*", "scenarios*.go"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) == 0 {
		t.Fatal("no scenarios*.go files under internal/verify")
	}
	for _, path := range matches {
		pkg := filepath.Base(filepath.Dir(path))
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range nameRE.FindAllSubmatch(text, -1) {
			got[string(m[1])] = pkg
		}
	}

	var missing []string
	for name, pkg := range got {
		section, ok := mapped[name]
		if !ok {
			missing = append(missing, name+" ("+pkg+")")
			continue
		}
		allowed := map[string]bool{}
		for _, p := range doc.Sections[section].Packages {
			allowed[p] = true
		}
		if !allowed[pkg] {
			t.Errorf("scenario %s in package %s is mapped under %s, whose packages are %v", name, pkg, section, doc.Sections[section].Packages)
		}
	}
	sort.Strings(missing)
	for _, name := range missing {
		t.Errorf("scenario %s is missing from coverage.json", name)
	}

	for name := range mapped {
		if _, ok := got[name]; !ok {
			t.Errorf("coverage.json names %s, which is not declared in scenarios*.go", name)
		}
	}
}
