package monitoring_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/services/monitoring"
)

func TestMonitoring_alarmEvaluation_putMetricData(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	now := time.Now().UTC().UnixMilli()

	putAlarmOp := contracts.QueryOperation{Name: "PutMetricAlarm", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	putAlarmValues := url.Values{
		"Action":             {"PutMetricAlarm"},
		"Version":            {contracts.MonitoringAPIVersion},
		"AlarmName":          {"cpu-high"},
		"MetricName":         {"CPUUtilization"},
		"Namespace":          {"Simulith/Test"},
		"Statistic":          {"Average"},
		"Period":             {"60"},
		"EvaluationPeriods":  {"1"},
		"Threshold":          {"80"},
		"ComparisonOperator": {"GreaterThanThreshold"},
	}
	putAlarmReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(putAlarmValues.Encode()))
	putAlarmReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putAlarmRec := httptest.NewRecorder()
	if !h.ServeOperation(putAlarmRec, putAlarmReq, putAlarmOp, putAlarmValues) {
		t.Fatal("expected PutMetricAlarm handled")
	}

	putMetricOp := contracts.QueryOperation{Name: "PutMetricData", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	putMetricValues := url.Values{
		"Action":                         {"PutMetricData"},
		"Version":                        {contracts.MonitoringAPIVersion},
		"Namespace":                      {"Simulith/Test"},
		"MetricData.member.1.MetricName": {"CPUUtilization"},
		"MetricData.member.1.Value":      {"95"},
		"MetricData.member.1.Timestamp":  {strconv.FormatInt(now, 10)},
	}
	putMetricReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(putMetricValues.Encode()))
	putMetricReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putMetricRec := httptest.NewRecorder()
	if !h.ServeOperation(putMetricRec, putMetricReq, putMetricOp, putMetricValues) {
		t.Fatal("expected PutMetricData handled")
	}

	descOp := contracts.QueryOperation{Name: "DescribeAlarms", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	descValues := url.Values{
		"Action":              {"DescribeAlarms"},
		"Version":             {contracts.MonitoringAPIVersion},
		"AlarmNames.member.1": {"cpu-high"},
	}
	descReq := httptest.NewRequest(http.MethodPost, "/", nil)
	descRec := httptest.NewRecorder()
	if !h.ServeOperation(descRec, descReq, descOp, descValues) {
		t.Fatal("expected DescribeAlarms handled")
	}
	body := descRec.Body.String()
	if !strings.Contains(body, "ALARM") {
		t.Fatalf("expected ALARM state, body=%s", body)
	}
}

func TestMonitoring_alarmEvaluation_okWhenBelowThreshold(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	now := time.Now().UTC().UnixMilli()

	putAlarmOp := contracts.QueryOperation{Name: "PutMetricAlarm", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	putAlarmValues := url.Values{
		"Action":             {"PutMetricAlarm"},
		"Version":            {contracts.MonitoringAPIVersion},
		"AlarmName":          {"cpu-low"},
		"MetricName":         {"CPUUtilization"},
		"Namespace":          {"Simulith/Test"},
		"Statistic":          {"Average"},
		"Period":             {"60"},
		"EvaluationPeriods":  {"1"},
		"Threshold":          {"80"},
		"ComparisonOperator": {"GreaterThanThreshold"},
	}
	putAlarmReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(putAlarmValues.Encode()))
	putAlarmReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putAlarmRec := httptest.NewRecorder()
	_ = h.ServeOperation(putAlarmRec, putAlarmReq, putAlarmOp, putAlarmValues)

	putMetricOp := contracts.QueryOperation{Name: "PutMetricData", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	putMetricValues := url.Values{
		"Action":                         {"PutMetricData"},
		"Version":                        {contracts.MonitoringAPIVersion},
		"Namespace":                      {"Simulith/Test"},
		"MetricData.member.1.MetricName": {"CPUUtilization"},
		"MetricData.member.1.Value":      {"10"},
		"MetricData.member.1.Timestamp":  {strconv.FormatInt(now, 10)},
	}
	putMetricReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(putMetricValues.Encode()))
	putMetricReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putMetricRec := httptest.NewRecorder()
	_ = h.ServeOperation(putMetricRec, putMetricReq, putMetricOp, putMetricValues)

	descOp := contracts.QueryOperation{Name: "DescribeAlarms", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	descValues := url.Values{
		"Action":              {"DescribeAlarms"},
		"Version":             {contracts.MonitoringAPIVersion},
		"AlarmNames.member.1": {"cpu-low"},
	}
	descReq := httptest.NewRequest(http.MethodPost, "/", nil)
	descRec := httptest.NewRecorder()
	_ = h.ServeOperation(descRec, descReq, descOp, descValues)
	if !strings.Contains(descRec.Body.String(), "<StateValue>OK</StateValue>") {
		t.Fatalf("expected OK state, body=%s", descRec.Body.String())
	}
}

func TestMonitoring_alarmEvaluation_datapointsToAlarm(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	now := time.Now().UTC().UnixMilli()
	periodSec := 60

	putAlarmOp := contracts.QueryOperation{Name: "PutMetricAlarm", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	putAlarmValues := url.Values{
		"Action":              {"PutMetricAlarm"},
		"Version":             {contracts.MonitoringAPIVersion},
		"AlarmName":           {"m-of-n"},
		"MetricName":          {"CPUUtilization"},
		"Namespace":           {"Simulith/Test"},
		"Statistic":           {"Average"},
		"Period":              {strconv.Itoa(periodSec)},
		"EvaluationPeriods":   {"3"},
		"DatapointsToAlarm":   {"2"},
		"Threshold":           {"80"},
		"ComparisonOperator":  {"GreaterThanThreshold"},
		"TreatMissingData":    {"breaching"},
	}
	putAlarmReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(putAlarmValues.Encode()))
	putAlarmReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putAlarmRec := httptest.NewRecorder()
	if !h.ServeOperation(putAlarmRec, putAlarmReq, putAlarmOp, putAlarmValues) {
		t.Fatal("expected PutMetricAlarm handled")
	}

	putMetricOp := contracts.QueryOperation{Name: "PutMetricData", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	for i, value := range []float64{95, 10, 95} {
		ts := metricPeriodStart(now, periodSec, 2-i) + 1000
		putMetricValues := url.Values{
			"Action":                         {"PutMetricData"},
			"Version":                        {contracts.MonitoringAPIVersion},
			"Namespace":                      {"Simulith/Test"},
			"MetricData.member.1.MetricName": {"CPUUtilization"},
			"MetricData.member.1.Value":      {strconv.FormatFloat(value, 'f', -1, 64)},
			"MetricData.member.1.Timestamp":  {strconv.FormatInt(ts, 10)},
		}
		putMetricReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(putMetricValues.Encode()))
		putMetricReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		putMetricRec := httptest.NewRecorder()
		if !h.ServeOperation(putMetricRec, putMetricReq, putMetricOp, putMetricValues) {
			t.Fatalf("expected PutMetricData handled for period %d", i)
		}
	}

	state := describeAlarmState(t, h, "m-of-n")
	if state != "ALARM" {
		t.Fatalf("expected ALARM with 2-of-3 breaching, got %s", state)
	}
}

func TestMonitoring_alarmEvaluation_treatMissingData_missing(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	now := time.Now().UTC().UnixMilli()

	putAlarmOp := contracts.QueryOperation{Name: "PutMetricAlarm", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	putAlarmValues := url.Values{
		"Action":             {"PutMetricAlarm"},
		"Version":            {contracts.MonitoringAPIVersion},
		"AlarmName":          {"sparse-missing"},
		"MetricName":         {"CPUUtilization"},
		"Namespace":          {"Simulith/Test"},
		"Statistic":          {"Average"},
		"Period":             {"60"},
		"EvaluationPeriods":  {"2"},
		"Threshold":          {"80"},
		"ComparisonOperator": {"GreaterThanThreshold"},
		"TreatMissingData":   {"missing"},
	}
	putAlarmReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(putAlarmValues.Encode()))
	putAlarmReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putAlarmRec := httptest.NewRecorder()
	_ = h.ServeOperation(putAlarmRec, putAlarmReq, putAlarmOp, putAlarmValues)

	putMetricOp := contracts.QueryOperation{Name: "PutMetricData", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	putMetricValues := url.Values{
		"Action":                         {"PutMetricData"},
		"Version":                        {contracts.MonitoringAPIVersion},
		"Namespace":                      {"Simulith/Test"},
		"MetricData.member.1.MetricName": {"CPUUtilization"},
		"MetricData.member.1.Value":      {"10"},
		"MetricData.member.1.Timestamp":  {strconv.FormatInt(metricPeriodStart(now, 60, 0)+1000, 10)},
	}
	putMetricReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(putMetricValues.Encode()))
	putMetricReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putMetricRec := httptest.NewRecorder()
	_ = h.ServeOperation(putMetricRec, putMetricReq, putMetricOp, putMetricValues)

	state := describeAlarmState(t, h, "sparse-missing")
	if state != "INSUFFICIENT_DATA" {
		t.Fatalf("expected INSUFFICIENT_DATA with sparse periods, got %s", state)
	}
}

func TestMonitoring_alarmEvaluation_treatMissingData_ignore(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	now := time.Now().UTC().UnixMilli()

	putAlarmOp := contracts.QueryOperation{Name: "PutMetricAlarm", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	putAlarmValues := url.Values{
		"Action":             {"PutMetricAlarm"},
		"Version":            {contracts.MonitoringAPIVersion},
		"AlarmName":          {"sparse-ignore"},
		"MetricName":         {"CPUUtilization"},
		"Namespace":          {"Simulith/Test"},
		"Statistic":          {"Average"},
		"Period":             {"60"},
		"EvaluationPeriods":  {"2"},
		"Threshold":          {"80"},
		"ComparisonOperator": {"GreaterThanThreshold"},
		"TreatMissingData":   {"ignore"},
	}
	putAlarmReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(putAlarmValues.Encode()))
	putAlarmReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putAlarmRec := httptest.NewRecorder()
	_ = h.ServeOperation(putAlarmRec, putAlarmReq, putAlarmOp, putAlarmValues)

	putMetricOp := contracts.QueryOperation{Name: "PutMetricData", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	putMetricValues := url.Values{
		"Action":                         {"PutMetricData"},
		"Version":                        {contracts.MonitoringAPIVersion},
		"Namespace":                      {"Simulith/Test"},
		"MetricData.member.1.MetricName": {"CPUUtilization"},
		"MetricData.member.1.Value":      {"10"},
		"MetricData.member.1.Timestamp":  {strconv.FormatInt(metricPeriodStart(now, 60, 0)+1000, 10)},
	}
	putMetricReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(putMetricValues.Encode()))
	putMetricReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putMetricRec := httptest.NewRecorder()
	_ = h.ServeOperation(putMetricRec, putMetricReq, putMetricOp, putMetricValues)

	state := describeAlarmState(t, h, "sparse-ignore")
	if state != "INSUFFICIENT_DATA" {
		t.Fatalf("expected INSUFFICIENT_DATA to be preserved with ignore, got %s", state)
	}
}

func metricPeriodStart(nowMs int64, periodSec, periodsBeforeCurrent int) int64 {
	periodMs := int64(periodSec) * 1000
	currentStart := (nowMs / periodMs) * periodMs
	return currentStart - int64(periodsBeforeCurrent)*periodMs
}

func describeAlarmState(t *testing.T, h *monitoring.Handler, alarmName string) string {
	t.Helper()
	descOp := contracts.QueryOperation{Name: "DescribeAlarms", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	descValues := url.Values{
		"Action":              {"DescribeAlarms"},
		"Version":             {contracts.MonitoringAPIVersion},
		"AlarmNames.member.1": {alarmName},
	}
	descReq := httptest.NewRequest(http.MethodPost, "/", nil)
	descRec := httptest.NewRecorder()
	if !h.ServeOperation(descRec, descReq, descOp, descValues) {
		t.Fatal("expected DescribeAlarms handled")
	}
	body := descRec.Body.String()
	switch {
	case strings.Contains(body, "<StateValue>ALARM</StateValue>"):
		return "ALARM"
	case strings.Contains(body, "<StateValue>OK</StateValue>"):
		return "OK"
	case strings.Contains(body, "<StateValue>INSUFFICIENT_DATA</StateValue>"):
		return "INSUFFICIENT_DATA"
	default:
		t.Fatalf("unknown alarm state in body=%s", body)
		return ""
	}
}
