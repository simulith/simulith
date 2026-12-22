package cloudwatch

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type insightsStageKind int

const (
	stageFields insightsStageKind = iota
	stageParse
	stageFilter
	stageSort
	stageDedup
	stageStats
	stageLimit
)

type insightsStage struct {
	kind insightsStageKind

	fields       []string
	parsePattern string
	parseNames   []string

	filterField string
	filterOp    string // like, not like, =, !=
	filterValue string

	sortField string
	sortDesc  bool

	dedupField string

	statsCount       bool
	statsCountBy     string
	statsBinField    string
	statsBinDuration time.Duration
	statsBinLabel    string

	limit int
}

type insightsPipeline struct {
	stages []insightsStage
	limit  int
}

func parseInsightsPipeline(query string) insightsPipeline {
	stages := make([]insightsStage, 0, 8)
	defaultLimit := 1000
	for _, raw := range splitInsightsQueryStages(query) {
		stage, ok := parseInsightsStage(raw)
		if !ok {
			continue
		}
		if stage.kind == stageLimit && stage.limit > 0 {
			defaultLimit = stage.limit
			continue
		}
		stages = append(stages, stage)
	}
	return insightsPipeline{stages: stages, limit: defaultLimit}
}

func splitInsightsQueryStages(query string) []string {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	var stages []string
	var b strings.Builder
	inRegex := false
	escaped := false
	for i := 0; i < len(query); i++ {
		c := query[i]
		if escaped {
			b.WriteByte(c)
			escaped = false
			continue
		}
		if c == '\\' {
			b.WriteByte(c)
			escaped = true
			continue
		}
		if c == '/' {
			inRegex = !inRegex
			b.WriteByte(c)
			continue
		}
		if c == '|' && !inRegex {
			if part := strings.TrimSpace(b.String()); part != "" {
				stages = append(stages, part)
			}
			b.Reset()
			continue
		}
		b.WriteByte(c)
	}
	if part := strings.TrimSpace(b.String()); part != "" {
		stages = append(stages, part)
	}
	return stages
}

func parseInsightsStage(raw string) (insightsStage, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return insightsStage{}, false
	}
	lower := strings.ToLower(raw)

	if m := regexp.MustCompile(`(?i)^fields\s+(.+)$`).FindStringSubmatch(raw); len(m) == 2 {
		return insightsStage{kind: stageFields, fields: parseInsightsFieldList(m[1])}, true
	}
	if m := regexp.MustCompile(`(?i)^parse\s+@message\s+/([^/]+)/`).FindStringSubmatch(raw); len(m) == 2 {
		return insightsStage{
			kind:         stageParse,
			parsePattern: m[1],
			parseNames:   parseInsightsNamedGroups(m[1]),
		}, true
	}
	if m := regexp.MustCompile(`(?i)^filter\s+(@?\w+)\s+not\s+like\s+/([^/]+)/`).FindStringSubmatch(raw); len(m) == 3 {
		return insightsStage{kind: stageFilter, filterField: m[1], filterOp: "not like", filterValue: m[2]}, true
	}
	if m := regexp.MustCompile(`(?i)^filter\s+(@?\w+)\s+not\s+like\s+'([^']+)'`).FindStringSubmatch(raw); len(m) == 3 {
		return insightsStage{kind: stageFilter, filterField: m[1], filterOp: "not like", filterValue: m[2]}, true
	}
	if m := regexp.MustCompile(`(?i)^filter\s+(@?\w+)\s+like\s+/([^/]+)/`).FindStringSubmatch(raw); len(m) == 3 {
		return insightsStage{kind: stageFilter, filterField: m[1], filterOp: "like", filterValue: m[2]}, true
	}
	if m := regexp.MustCompile(`(?i)^filter\s+(@?\w+)\s+like\s+'([^']+)'`).FindStringSubmatch(raw); len(m) == 3 {
		return insightsStage{kind: stageFilter, filterField: m[1], filterOp: "like", filterValue: m[2]}, true
	}
	if m := regexp.MustCompile(`(?i)^filter\s+(@?\w+)\s*!=\s*'([^']+)'`).FindStringSubmatch(raw); len(m) == 3 {
		return insightsStage{kind: stageFilter, filterField: m[1], filterOp: "!=", filterValue: m[2]}, true
	}
	if m := regexp.MustCompile(`(?i)^filter\s+(@?\w+)\s*=\s*'([^']+)'`).FindStringSubmatch(raw); len(m) == 3 {
		return insightsStage{kind: stageFilter, filterField: m[1], filterOp: "=", filterValue: m[2]}, true
	}
	if m := regexp.MustCompile(`(?i)^sort\s+(@?\w+)\s+(asc|desc)$`).FindStringSubmatch(raw); len(m) == 3 {
		return insightsStage{kind: stageSort, sortField: m[1], sortDesc: strings.EqualFold(m[2], "desc")}, true
	}
	if strings.Contains(lower, "sort @timestamp asc") {
		return insightsStage{kind: stageSort, sortField: "@timestamp", sortDesc: false}, true
	}
	if strings.Contains(lower, "sort @timestamp desc") {
		return insightsStage{kind: stageSort, sortField: "@timestamp", sortDesc: true}, true
	}
	if m := regexp.MustCompile(`(?i)^dedup\s+(@?\w+)$`).FindStringSubmatch(raw); len(m) == 2 {
		return insightsStage{kind: stageDedup, dedupField: m[1]}, true
	}
	if m := regexp.MustCompile(`(?i)^stats\s+count\s*\(\s*\)\s+by\s+bin\s*\(\s*(@\w+)\s*,\s*(\d+)\s*([mhd])\s*\)`).FindStringSubmatch(raw); len(m) == 4 {
		stage := insightsStage{kind: stageStats, statsCount: true, statsBinField: m[1]}
		if n, err := strconv.Atoi(m[2]); err == nil && n > 0 {
			stage.statsBinDuration = parseInsightsBinDuration(n, m[3])
		}
		stage.statsBinLabel = fmt.Sprintf("bin(%s, %s%s)", m[1], m[2], strings.ToLower(m[3]))
		return stage, true
	}
	if m := regexp.MustCompile(`(?i)^stats\s+count\s*\(\s*\)\s+by\s+(@?\w+)`).FindStringSubmatch(raw); len(m) == 2 {
		return insightsStage{kind: stageStats, statsCount: true, statsCountBy: m[1]}, true
	}
	if strings.Contains(lower, "stats count()") {
		return insightsStage{kind: stageStats, statsCount: true}, true
	}
	if m := regexp.MustCompile(`(?i)^limit\s+(\d+)$`).FindStringSubmatch(raw); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return insightsStage{kind: stageLimit, limit: n}, true
		}
	}
	return insightsStage{}, false
}

func (p insightsPipeline) messagePrefilter() (pattern string, negated bool) {
	for _, stage := range p.stages {
		if stage.kind != stageFilter || stage.filterField != "@message" {
			continue
		}
		switch stage.filterOp {
		case "like":
			return stage.filterValue, false
		case "not like":
			return stage.filterValue, true
		}
	}
	return "", false
}

func (p insightsPipeline) needsStatsFetch() bool {
	for _, stage := range p.stages {
		if stage.kind == stageStats {
			return true
		}
	}
	return false
}

func executeInsightsPipeline(events []insightsEvent, pipeline insightsPipeline) [][]insightsField {
	working := append([]insightsEvent(nil), events...)
	var statsStage *insightsStage

	for i := range pipeline.stages {
		stage := pipeline.stages[i]
		switch stage.kind {
		case stageParse:
			for j := range working {
				applyInsightsParseStage(&working[j], stage)
			}
		case stageFilter:
			filtered := make([]insightsEvent, 0, len(working))
			for _, ev := range working {
				if matchesInsightsFilterStage(ev, stage) {
					filtered = append(filtered, ev)
				}
			}
			working = filtered
		case stageSort:
			sortInsightsEventsByField(working, stage.sortField, stage.sortDesc)
		case stageDedup:
			working = dedupInsightsEvents(working, stage.dedupField)
		case stageStats:
			statsStage = &pipeline.stages[i]
		case stageFields, stageLimit:
			// applied at output
		}
	}

	if statsStage != nil {
		return buildStatsFromStage(working, *statsStage, pipeline.limit)
	}

	fields := defaultInsightsFields()
	for _, stage := range pipeline.stages {
		if stage.kind == stageFields && len(stage.fields) > 0 {
			fields = stage.fields
			break
		}
	}

	if len(working) > pipeline.limit {
		working = working[:pipeline.limit]
	}

	results := make([][]insightsField, 0, len(working))
	for _, ev := range working {
		row := make([]insightsField, 0, len(fields))
		for _, field := range fields {
			if value, ok := insightsFieldValue(ev, field); ok {
				row = append(row, insightsField{Field: field, Value: value})
			}
		}
		if len(row) > 0 {
			results = append(results, row)
		}
	}
	return results
}

func applyInsightsParseStage(ev *insightsEvent, stage insightsStage) {
	if stage.parsePattern == "" || len(stage.parseNames) == 0 {
		return
	}
	re, err := regexp.Compile(stage.parsePattern)
	if err != nil {
		return
	}
	matches := re.FindStringSubmatch(ev.message)
	if matches == nil {
		return
	}
	if ev.parsed == nil {
		ev.parsed = make(map[string]string, len(stage.parseNames))
	}
	for i, name := range stage.parseNames {
		if i+1 < len(matches) {
			ev.parsed[name] = matches[i+1]
		}
	}
}

func matchesInsightsFilterStage(ev insightsEvent, stage insightsStage) bool {
	value, ok := insightsFieldValue(ev, stage.filterField)
	if !ok {
		value = ""
	}
	switch stage.filterOp {
	case "like":
		if strings.Contains(stage.filterValue, "*") || strings.Contains(stage.filterValue, "?") {
			re, err := regexp.Compile(wildcardToRegex(stage.filterValue))
			if err != nil {
				return strings.Contains(value, stage.filterValue)
			}
			return re.MatchString(value)
		}
		return strings.Contains(value, stage.filterValue)
	case "not like":
		return !matchesInsightsFilterStage(ev, insightsStage{filterField: stage.filterField, filterOp: "like", filterValue: stage.filterValue})
	case "=":
		return value == stage.filterValue
	case "!=":
		return value != stage.filterValue
	default:
		return true
	}
}

func wildcardToRegex(pattern string) string {
	var b strings.Builder
	b.WriteString("^")
	for _, r := range pattern {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		case '.', '+', '(', ')', '[', ']', '{', '}', '|', '^', '$', '\\':
			b.WriteRune('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteString("$")
	return b.String()
}

func sortInsightsEventsByField(events []insightsEvent, field string, desc bool) {
	if field == "" {
		field = "@timestamp"
	}
	sort.Slice(events, func(i, j int) bool {
		left, lok := insightsFieldValue(events[i], field)
		right, rok := insightsFieldValue(events[j], field)
		if !lok {
			left = ""
		}
		if !rok {
			right = ""
		}
		if left == right {
			return events[i].timestampMs < events[j].timestampMs
		}
		if desc {
			return left > right
		}
		return left < right
	})
}

func dedupInsightsEvents(events []insightsEvent, field string) []insightsEvent {
	if field == "" {
		return events
	}
	seen := map[string]struct{}{}
	out := make([]insightsEvent, 0, len(events))
	for _, ev := range events {
		key, ok := insightsFieldValue(ev, field)
		if !ok {
			out = append(out, ev)
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, ev)
	}
	return out
}

func buildStatsFromStage(events []insightsEvent, stage insightsStage, limit int) [][]insightsField {
	parsed := parsedInsightsQuery{
		limit:            limit,
		statsCount:       stage.statsCount,
		statsCountBy:     stage.statsCountBy,
		statsBinField:    stage.statsBinField,
		statsBinDuration: stage.statsBinDuration,
		statsBinLabel:    stage.statsBinLabel,
	}
	if parsed.statsBinDuration > 0 {
		return buildStatsBinResults(events, parsed)
	}
	return buildStatsCountResults(events, parsed)
}
