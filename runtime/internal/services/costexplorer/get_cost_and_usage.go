package costexplorer

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) getCostAndUsage(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var in getCostAndUsageInput
	if err := json.Unmarshal(body, &in); err != nil {
		writeValidation(w, op, "Malformed request body")
		return
	}
	if in.TimePeriod == nil || strings.TrimSpace(in.TimePeriod.Start) == "" || strings.TrimSpace(in.TimePeriod.End) == "" {
		writeValidation(w, op, "TimePeriod.Start and TimePeriod.End are required")
		return
	}
	start, err := parseDay(in.TimePeriod.Start)
	if err != nil {
		writeValidation(w, op, "Invalid TimePeriod.Start")
		return
	}
	end, err := parseDay(in.TimePeriod.End)
	if err != nil {
		writeValidation(w, op, "Invalid TimePeriod.End")
		return
	}
	if !end.After(start) {
		writeValidation(w, op, "TimePeriod.End must be after TimePeriod.Start")
		return
	}

	granularity := strings.ToUpper(strings.TrimSpace(in.Granularity))
	if granularity == "" {
		granularity = "DAILY"
	}
	if granularity != "DAILY" && granularity != "MONTHLY" {
		writeValidation(w, op, "Granularity must be DAILY or MONTHLY")
		return
	}

	metrics := in.Metrics
	if len(metrics) == 0 {
		metrics = []string{"UnblendedCost"}
	}
	for _, m := range metrics {
		if m != "UnblendedCost" && m != "UsageQuantity" {
			writeValidation(w, op, "Unsupported metric: "+m)
			return
		}
	}

	groupService := false
	groupUsageType := false
	for _, g := range in.GroupBy {
		if !strings.EqualFold(g.Type, "DIMENSION") {
			continue
		}
		switch strings.ToUpper(strings.TrimSpace(g.Key)) {
		case "SERVICE":
			groupService = true
		case "USAGE_TYPE":
			groupUsageType = true
		}
	}
	if groupService && groupUsageType {
		writeValidation(w, op, "GroupBy SERVICE and USAGE_TYPE are mutually exclusive in this subset")
		return
	}

	startDay := start.Format("2006-01-02")
	endDay := end.Format("2006-01-02")

	rows, err := h.Store.ListCostUsage(context.Background(), startDay, endDay)
	if err != nil {
		writeValidation(w, op, "Failed to load usage: "+err.Error())
		return
	}

	results := buildResults(start, end, granularity, groupService, groupUsageType, metrics, rows)
	out := getCostAndUsageOutput{
		ResultsByTime:            results,
		DimensionValueAttributes: []any{},
	}
	writeJSON(w, op, out)
}

func parseDay(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if len(s) > 10 {
		s = s[:10]
	}
	return time.Parse("2006-01-02", s)
}

type agg struct {
	cost      float64
	usage     float64
	bySvc     map[string]*agg
	byUsage   map[string]*agg
}

func newAgg() *agg {
	return &agg{bySvc: make(map[string]*agg), byUsage: make(map[string]*agg)}
}

func (a *agg) add(awsService string, qty float64, usageType string) {
	c := EstimateUSD(awsService, usageType, qty)
	a.cost += c
	a.usage += qty
	if awsService != "" {
		sub := a.bySvc[awsService]
		if sub == nil {
			sub = newAgg()
			a.bySvc[awsService] = sub
		}
		sub.cost += c
		sub.usage += qty
	}
	if usageType != "" {
		ut := a.byUsage[usageType]
		if ut == nil {
			ut = newAgg()
			a.byUsage[usageType] = ut
		}
		ut.cost += c
		ut.usage += qty
	}
}

func buildResults(start, end time.Time, granularity string, groupService, groupUsageType bool, metrics []string, rows []state.CostUsageRow) []resultByTime {
	buckets := make(map[string]*agg)

	for _, r := range rows {
		key := bucketKey(r.Day, granularity)
		b := buckets[key]
		if b == nil {
			b = newAgg()
			buckets[key] = b
		}
		b.add(r.AWSService, r.Quantity, r.UsageType)
	}

	keys := make([]string, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var results []resultByTime
	for _, key := range keys {
		b := buckets[key]
		period := bucketTimePeriod(key, granularity, start, end)
		rbt := resultByTime{
			TimePeriod: period,
			Estimated:  true,
		}
		if groupService {
			var groups []group
			svcNames := make([]string, 0, len(b.bySvc))
			for name := range b.bySvc {
				svcNames = append(svcNames, name)
			}
			sort.Strings(svcNames)
			for _, name := range svcNames {
				sub := b.bySvc[name]
				groups = append(groups, group{
					Keys:    []string{name},
					Metrics: metricsMap(metrics, sub),
				})
			}
			rbt.Groups = groups
		} else if groupUsageType {
			var groups []group
			names := make([]string, 0, len(b.byUsage))
			for name := range b.byUsage {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				sub := b.byUsage[name]
				groups = append(groups, group{
					Keys:    []string{name},
					Metrics: metricsMap(metrics, sub),
				})
			}
			rbt.Groups = groups
		} else {
			rbt.Total = metricsMap(metrics, b)
		}
		results = append(results, rbt)
	}

	if len(results) == 0 {
		period := resultByTime{
			TimePeriod: timePeriod{Start: startDayStr(start), End: endDayStr(end)},
			Estimated:  true,
			Total:      metricsMap(metrics, newAgg()),
		}
		results = append(results, period)
	}
	return results
}

func metricsMap(metrics []string, a *agg) map[string]metricValue {
	out := make(map[string]metricValue)
	for _, m := range metrics {
		switch m {
		case "UnblendedCost":
			out[m] = metricValue{Amount: metricAmount(a.cost), Unit: "USD"}
		case "UsageQuantity":
			out[m] = metricValue{Amount: metricAmount(a.usage), Unit: "Requests"}
		}
	}
	return out
}

func bucketKey(day, granularity string) string {
	if granularity == "MONTHLY" {
		return day[:7] // YYYY-MM
	}
	return day
}

func bucketTimePeriod(key, granularity string, start, end time.Time) timePeriod {
	if granularity == "MONTHLY" {
		t, _ := time.Parse("2006-01", key)
		startP := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
		endP := startP.AddDate(0, 1, 0)
		if endP.After(end) {
			endP = end
		}
		if startP.Before(start) {
			startP = start
		}
		return timePeriod{Start: startDayStr(startP), End: startDayStr(endP)}
	}
	day, _ := time.Parse("2006-01-02", key)
	endDay := day.AddDate(0, 0, 1)
	return timePeriod{Start: startDayStr(day), End: startDayStr(endDay)}
}

func startDayStr(t time.Time) string {
	return t.UTC().Format("2006-01-02")
}

func endDayStr(t time.Time) string {
	return t.UTC().Format("2006-01-02")
}
