// Package fixtures stores normalized AWS verify responses and replays them in CI.
//
// A recording is one JSON file per scenario. Volatile queue-name timestamps
// (simulith-verify-<unix>-) are stripped so a later run can compare Simulith
// to the captured AWS body without replaying raw HTTP.
package fixtures

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const Schema = 1

// queueStamp matches the per-run prefix simulith-verify-<unix>-.
var queueStamp = regexp.MustCompile(`simulith-verify-[0-9]+-`)

// Step is one compared AWS response inside a scenario.
type Step struct {
	Op   string          `json:"op"`
	Body json.RawMessage `json:"body"`
}

// File is the on-disk document for one scenario.
type File struct {
	Schema   int    `json:"schema"`
	Service  string `json:"service"`
	Scenario string `json:"scenario"`
	Source   string `json:"source"`
	Steps    []Step `json:"steps"`
}

// Session records or replays scenario files in a directory.
type Session struct {
	dir      string
	service  string
	source   string
	record   bool
	loaded   map[string]*File
	scenario string
	steps    []Step
	cursor   int
	hasFile  bool
}

// OpenRecord creates dir when needed and writes a file per successful scenario.
// source is "aws" for a real account or "stand-in" when the AWS client is not AWS.
func OpenRecord(dir, service, source string) (*Session, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create fixture dir: %w", err)
	}
	if source == "" {
		source = "aws"
	}
	return &Session{dir: dir, service: service, source: source, record: true}, nil
}

// OpenReplay loads every *.json fixture in dir for service.
func OpenReplay(dir, service string) (*Session, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read fixture dir: %w", err)
	}
	loaded := make(map[string]*File)
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, ent.Name())
		body, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read fixture %s: %w", ent.Name(), err)
		}
		var doc File
		if err := json.Unmarshal(body, &doc); err != nil {
			return nil, fmt.Errorf("parse fixture %s: %w", ent.Name(), err)
		}
		if doc.Schema != Schema {
			return nil, fmt.Errorf("fixture %s: schema %d, want %d", ent.Name(), doc.Schema, Schema)
		}
		if doc.Service != "" && doc.Service != service {
			return nil, fmt.Errorf("fixture %s: service %q, want %q", ent.Name(), doc.Service, service)
		}
		if doc.Scenario == "" {
			return nil, fmt.Errorf("fixture %s: missing scenario", ent.Name())
		}
		for i := range doc.Steps {
			doc.Steps[i].Body = compactRaw(doc.Steps[i].Body)
		}
		loaded[doc.Scenario] = &doc
	}
	if len(loaded) == 0 {
		return nil, fmt.Errorf("no fixtures in %s", dir)
	}
	return &Session{dir: dir, service: service, loaded: loaded}, nil
}

// Recording reports whether the session writes files.
func (s *Session) Recording() bool {
	return s != nil && s.record
}

// Begin starts a scenario. Call Finish after it returns.
func (s *Session) Begin(scenario string) {
	if s == nil {
		return
	}
	s.scenario = scenario
	s.steps = nil
	s.cursor = 0
	s.hasFile = false
	if s.record {
		return
	}
	if doc, ok := s.loaded[scenario]; ok {
		s.steps = doc.Steps
		s.hasFile = true
	}
}

// HasFixture reports whether the current scenario has a recorded file (replay only).
func (s *Session) HasFixture() bool {
	return s != nil && s.hasFile
}

// Add appends a stabilized AWS body while recording.
func (s *Session) Add(op string, body []byte) {
	if s == nil || !s.record {
		return
	}
	s.steps = append(s.steps, Step{Op: op, Body: compactRaw(body)})
}

// Next returns the next recorded body for op.
func (s *Session) Next(op string) (json.RawMessage, error) {
	if s == nil {
		return nil, fmt.Errorf("no fixture session")
	}
	if s.cursor >= len(s.steps) {
		return nil, fmt.Errorf("fixture %s: no recorded step left for %s", s.scenario, op)
	}
	step := s.steps[s.cursor]
	s.cursor++
	if step.Op != "" && step.Op != op {
		return nil, fmt.Errorf("fixture %s: step %d is %s, replay asked for %s", s.scenario, s.cursor, step.Op, op)
	}
	return step.Body, nil
}

// Finish writes the scenario file when recording a passing run with steps,
// or checks that replay consumed every step.
func (s *Session) Finish(passed bool) error {
	if s == nil {
		return nil
	}
	if s.record {
		if !passed || len(s.steps) == 0 {
			return nil
		}
		return s.write()
	}
	if !passed || !s.hasFile {
		return nil
	}
	if s.cursor != len(s.steps) {
		return fmt.Errorf("fixture %s: consumed %d of %d steps", s.scenario, s.cursor, len(s.steps))
	}
	return nil
}

func (s *Session) write() error {
	name, err := fileName(s.scenario)
	if err != nil {
		return err
	}
	doc := File{
		Schema:   Schema,
		Service:  s.service,
		Scenario: s.scenario,
		Source:   s.source,
		Steps:    s.steps,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("encode fixture %s: %w", s.scenario, err)
	}
	raw = append(raw, '\n')
	path := filepath.Join(s.dir, name)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return fmt.Errorf("write fixture %s: %w", name, err)
	}
	return nil
}

func fileName(scenario string) (string, error) {
	if scenario == "" || strings.Contains(scenario, "..") || strings.ContainsAny(scenario, `/\`) {
		return "", fmt.Errorf("invalid fixture scenario name %q", scenario)
	}
	return scenario + ".json", nil
}

// StabilizeSQS strips per-run verify queue timestamps so two runs of the same
// scenario compare equal. It does not remove account ids; SQS normalization does that.
func StabilizeSQS(raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	return queueStamp.ReplaceAll(raw, []byte("simulith-verify-"))
}

func compactRaw(raw []byte) json.RawMessage {
	raw = bytes.TrimSpace(StabilizeSQS(raw))
	if len(raw) == 0 {
		return json.RawMessage(`{}`)
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return json.RawMessage(raw)
	}
	out, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage(raw)
	}
	return out
}

// Scenarios returns recorded scenario names in sorted order (replay sessions).
func (s *Session) Scenarios() []string {
	if s == nil || s.record {
		return nil
	}
	names := make([]string, 0, len(s.loaded))
	for name := range s.loaded {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
