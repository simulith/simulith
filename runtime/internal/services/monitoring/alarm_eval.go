package monitoring

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

type metricKey struct {
	namespace      string
	metricName     string
	dimensionsJSON string
}

type periodEval int

const (
	periodMissing periodEval = iota
	periodOK
	periodBreaching
)

func (h *Handler) evaluateAlarmsForMetric(ctx context.Context, namespace, metricName, dimensionsJSON string) {
	if h.Alarms == nil || h.Store == nil {
		return
	}
	alarms, err := h.Alarms.DescribeAlarms(ctx, nil)
	if err != nil {
		return
	}
	for _, alarm := range alarms {
		if !alarmMatchesMetric(alarm, namespace, metricName, dimensionsJSON) {
			continue
		}
		h.evaluateAlarm(ctx, alarm)
	}
}

func (h *Handler) evaluateAlarm(ctx context.Context, alarm state.StoredCloudWatchAlarm) {
	newState, reason := computeAlarmState(ctx, h.Store, alarm)
	_ = h.applyAlarmStateTransition(ctx, alarm, newState, reason)
}

func (h *Handler) applyAlarmStateTransition(ctx context.Context, alarm state.StoredCloudWatchAlarm, newState, reason string) error {
	if newState == alarm.StateValue && reason == alarm.StateReason {
		return nil
	}
	oldState := alarm.StateValue
	if err := h.Alarms.UpdateAlarmState(ctx, alarm.AlarmName, newState, reason, time.Now().UTC().UnixMilli()); err != nil {
		return err
	}
	h.dispatchAlarmActions(ctx, alarm, oldState, newState, reason)
	return nil
}

func alarmMatchesMetric(alarm state.StoredCloudWatchAlarm, namespace, metricName, dimensionsJSON string) bool {
	if alarm.Namespace != namespace || alarm.MetricName != metricName {
		return false
	}
	if dimensionsJSON != "" && alarm.DimensionsJSON != dimensionsJSON {
		return false
	}
	return true
}

func computeAlarmState(ctx context.Context, store state.CloudWatchMetricsStore, alarm state.StoredCloudWatchAlarm) (string, string) {
	if alarm.Period <= 0 || alarm.EvaluationPeriods <= 0 {
		return "INSUFFICIENT_DATA", "Insufficient Data: invalid alarm period configuration"
	}
	datapointsToAlarm := effectiveDatapointsToAlarm(alarm)

	now := time.Now().UTC().UnixMilli()
	periods, lastValue, hasValue := collectPeriodEvaluations(ctx, store, alarm, now)
	treat := normalizeTreatMissingData(alarm.TreatMissingData)

	breachCount := 0
	hasMissing := false
	for _, status := range periods {
		switch status {
		case periodBreaching:
			breachCount++
		case periodMissing:
			hasMissing = true
			switch treat {
			case "breaching":
				breachCount++
			case "ignore":
				return alarm.StateValue, alarm.StateReason
			case "notBreaching":
				// missing counts as within threshold
			case "missing":
				// handled after loop
			}
		}
	}

	if treat == "missing" && hasMissing {
		return "INSUFFICIENT_DATA", fmt.Sprintf(
			"Insufficient Data: %d datapoint(s) were unknown.",
			alarm.EvaluationPeriods,
		)
	}

	if !hasValue {
		lastValue = alarm.Threshold
	}
	if breachCount >= datapointsToAlarm {
		return "ALARM", thresholdCrossedReason(alarm.ComparisonOperator, lastValue, alarm.Threshold, true)
	}
	return "OK", thresholdCrossedReason(alarm.ComparisonOperator, lastValue, alarm.Threshold, false)
}

func collectPeriodEvaluations(ctx context.Context, store state.CloudWatchMetricsStore, alarm state.StoredCloudWatchAlarm, nowMs int64) ([]periodEval, float64, bool) {
	periodMs := int64(alarm.Period) * 1000
	currentStart := (nowMs / periodMs) * periodMs
	windowStart := currentStart - int64(alarm.EvaluationPeriods-1)*periodMs

	stats, err := store.GetMetricStatistics(
		ctx,
		alarm.Namespace,
		alarm.MetricName,
		alarm.DimensionsJSON,
		windowStart,
		nowMs,
		alarm.Period,
		[]string{alarm.Statistic},
	)
	if err != nil {
		return insufficientPeriods(alarm.EvaluationPeriods), 0, false
	}

	byTS := make(map[int64]map[string]any, len(stats))
	for _, dp := range stats {
		ts, ok := dp["Timestamp"].(int64)
		if !ok {
			continue
		}
		byTS[ts] = dp
	}

	out := make([]periodEval, alarm.EvaluationPeriods)
	var lastValue float64
	var hasValue bool
	for i := 0; i < alarm.EvaluationPeriods; i++ {
		start := windowStart + int64(i)*periodMs
		dp, ok := byTS[start]
		if !ok {
			out[i] = periodMissing
			continue
		}
		value, ok := statisticValue(dp, alarm.Statistic)
		if !ok {
			out[i] = periodMissing
			continue
		}
		lastValue = value
		hasValue = true
		if comparisonBreaches(alarm.ComparisonOperator, value, alarm.Threshold) {
			out[i] = periodBreaching
		} else {
			out[i] = periodOK
		}
	}
	return out, lastValue, hasValue
}

func insufficientPeriods(n int) []periodEval {
	out := make([]periodEval, n)
	for i := range out {
		out[i] = periodMissing
	}
	return out
}

func effectiveDatapointsToAlarm(alarm state.StoredCloudWatchAlarm) int {
	if alarm.DatapointsToAlarm > 0 {
		return alarm.DatapointsToAlarm
	}
	return alarm.EvaluationPeriods
}

func normalizeTreatMissingData(value string) string {
	switch strings.TrimSpace(value) {
	case "breaching", "notBreaching", "ignore":
		return strings.TrimSpace(value)
	default:
		return "missing"
	}
}

func statisticValue(dp map[string]any, statistic string) (float64, bool) {
	key := strings.TrimSpace(statistic)
	if key == "" {
		key = "Average"
	}
	v, ok := dp[key].(float64)
	return v, ok
}

func comparisonBreaches(op string, value, threshold float64) bool {
	switch strings.TrimSpace(op) {
	case "GreaterThanThreshold":
		return value > threshold
	case "GreaterThanOrEqualToThreshold":
		return value >= threshold
	case "LessThanThreshold":
		return value < threshold
	case "LessThanOrEqualToThreshold":
		return value <= threshold
	default:
		return false
	}
}

func thresholdCrossedReason(op string, value, threshold float64, breaching bool) string {
	op = strings.TrimSpace(op)
	verb := "was not "
	if breaching {
		verb = "was "
	}
	relation := "greater than"
	switch op {
	case "GreaterThanOrEqualToThreshold":
		relation = "greater than or equal to"
	case "LessThanThreshold":
		relation = "less than"
	case "LessThanOrEqualToThreshold":
		relation = "less than or equal to"
	}
	return fmt.Sprintf(
		"Threshold Crossed: 1 datapoint [%.1f] %sthe %s threshold (%.1f).",
		value,
		verb,
		relation,
		threshold,
	)
}

func metricKeysFromDatapoints(points []state.StoredCloudWatchMetricDatapoint) []metricKey {
	seen := map[metricKey]struct{}{}
	var out []metricKey
	for _, p := range points {
		k := metricKey{
			namespace:      p.Namespace,
			metricName:     p.MetricName,
			dimensionsJSON: p.DimensionsJSON,
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, k)
	}
	return out
}
