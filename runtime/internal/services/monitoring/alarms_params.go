package monitoring

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

const initialAlarmStateReason = "Unchecked: Initial alarm creation"

func parsePutMetricAlarm(values url.Values) (state.StoredCloudWatchAlarm, error) {
	name := strings.TrimSpace(values.Get("AlarmName"))
	if name == "" {
		return state.StoredCloudWatchAlarm{}, errValidation("AlarmName is required")
	}
	metricName := strings.TrimSpace(values.Get("MetricName"))
	namespace := strings.TrimSpace(values.Get("Namespace"))
	if metricName == "" || namespace == "" {
		return state.StoredCloudWatchAlarm{}, errValidation("MetricName and Namespace are required")
	}
	statistic := strings.TrimSpace(values.Get("Statistic"))
	if statistic == "" {
		statistic = strings.TrimSpace(values.Get("ExtendedStatistic"))
	}
	if statistic == "" {
		return state.StoredCloudWatchAlarm{}, errValidation("Statistic is required")
	}
	period, err := parsePositiveInt(values.Get("Period"), "Period")
	if err != nil {
		return state.StoredCloudWatchAlarm{}, err
	}
	evalPeriods, err := parsePositiveInt(values.Get("EvaluationPeriods"), "EvaluationPeriods")
	if err != nil {
		return state.StoredCloudWatchAlarm{}, err
	}
	datapointsToAlarm := evalPeriods
	if raw := strings.TrimSpace(values.Get("DatapointsToAlarm")); raw != "" {
		datapointsToAlarm, err = parsePositiveInt(raw, "DatapointsToAlarm")
		if err != nil {
			return state.StoredCloudWatchAlarm{}, err
		}
		if datapointsToAlarm > evalPeriods {
			return state.StoredCloudWatchAlarm{}, errValidation("DatapointsToAlarm must be less than or equal to EvaluationPeriods")
		}
	}
	thresholdStr := strings.TrimSpace(values.Get("Threshold"))
	if thresholdStr == "" {
		return state.StoredCloudWatchAlarm{}, errValidation("Threshold is required")
	}
	threshold, err := strconv.ParseFloat(thresholdStr, 64)
	if err != nil {
		return state.StoredCloudWatchAlarm{}, errValidation("invalid Threshold")
	}
	comparison := strings.TrimSpace(values.Get("ComparisonOperator"))
	if comparison == "" {
		return state.StoredCloudWatchAlarm{}, errValidation("ComparisonOperator is required")
	}
	dims, err := parseDimensions(values, "Dimensions")
	if err != nil {
		return state.StoredCloudWatchAlarm{}, err
	}
	dimJSON, err := state.CanonicalDimensionsJSON(dims)
	if err != nil {
		return state.StoredCloudWatchAlarm{}, err
	}
	okActions, err := encodeActions(memberValues(values, "OKActions"))
	if err != nil {
		return state.StoredCloudWatchAlarm{}, err
	}
	alarmActions, err := encodeActions(memberValues(values, "AlarmActions"))
	if err != nil {
		return state.StoredCloudWatchAlarm{}, err
	}
	insufficientActions, err := encodeActions(memberValues(values, "InsufficientDataActions"))
	if err != nil {
		return state.StoredCloudWatchAlarm{}, err
	}
	actionsEnabled := true
	if raw := strings.TrimSpace(values.Get("ActionsEnabled")); raw != "" {
		actionsEnabled = strings.EqualFold(raw, "true")
	}
	treatMissing := strings.TrimSpace(values.Get("TreatMissingData"))
	if treatMissing == "" {
		treatMissing = "missing"
	}
	if !isValidTreatMissingData(treatMissing) {
		return state.StoredCloudWatchAlarm{}, errValidation("TreatMissingData must be missing, ignore, breaching, or notBreaching")
	}
	unit := strings.TrimSpace(values.Get("Unit"))
	if unit == "" {
		unit = "None"
	}
	now := time.Now().UTC().UnixMilli()
	return state.StoredCloudWatchAlarm{
		AlarmName:                   name,
		AlarmDescription:            strings.TrimSpace(values.Get("AlarmDescription")),
		ActionsEnabled:              actionsEnabled,
		OKActionsJSON:               okActions,
		AlarmActionsJSON:            alarmActions,
		InsufficientDataActionsJSON: insufficientActions,
		StateValue:                  "INSUFFICIENT_DATA",
		StateReason:                 initialAlarmStateReason,
		StateUpdatedMs:              now,
		MetricName:                  metricName,
		Namespace:                   namespace,
		Statistic:                   statistic,
		DimensionsJSON:              dimJSON,
		Period:                      period,
		EvaluationPeriods:           evalPeriods,
		DatapointsToAlarm:           datapointsToAlarm,
		Threshold:                   threshold,
		ComparisonOperator:          comparison,
		TreatMissingData:            treatMissing,
		Unit:                        unit,
	}, nil
}

func parseDescribeAlarmNames(values url.Values) []string {
	return memberValues(values, "AlarmNames")
}

func parseDeleteAlarmNames(values url.Values) ([]string, error) {
	names := memberValues(values, "AlarmNames")
	if len(names) == 0 {
		return nil, errValidation("AlarmNames must not be empty")
	}
	return names, nil
}

func parseSetAlarmState(values url.Values) (name, stateValue, reason string, err error) {
	name = strings.TrimSpace(values.Get("AlarmName"))
	if name == "" {
		return "", "", "", errValidation("AlarmName is required")
	}
	stateValue = strings.TrimSpace(values.Get("StateValue"))
	switch stateValue {
	case "OK", "ALARM", "INSUFFICIENT_DATA":
	default:
		return "", "", "", errValidation("StateValue must be OK, ALARM, or INSUFFICIENT_DATA")
	}
	reason = strings.TrimSpace(values.Get("StateReason"))
	if reason == "" {
		return "", "", "", errValidation("StateReason is required")
	}
	return name, stateValue, reason, nil
}

func isValidTreatMissingData(value string) bool {
	switch strings.TrimSpace(value) {
	case "missing", "ignore", "breaching", "notBreaching":
		return true
	default:
		return false
	}
}

func parsePositiveInt(raw, field string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, errValidation(field + " is required")
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, errValidation(field + " must be a positive integer")
	}
	return n, nil
}

func encodeActions(actions []string) (string, error) {
	if len(actions) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(actions)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
