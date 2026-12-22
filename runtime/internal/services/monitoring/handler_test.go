package monitoring_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/services/monitoring"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testHandler(t *testing.T) *monitoring.Handler {
	t.Helper()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return monitoring.NewHandler(store, "us-east-1", "")
}

func TestMonitoring_putDescribeDeleteAlarms(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	putOp := contracts.QueryOperation{
		Name:           "PutMetricAlarm",
		EndpointPrefix: "monitoring",
		APIVersion:     contracts.MonitoringAPIVersion,
	}
	putValues := url.Values{
		"Action":              {"PutMetricAlarm"},
		"Version":             {contracts.MonitoringAPIVersion},
		"AlarmName":           {"cpu-high"},
		"AlarmDescription":    {"demo alarm"},
		"MetricName":          {"CPUUtilization"},
		"Namespace":           {"AWS/EC2"},
		"Statistic":           {"Average"},
		"Period":              {"300"},
		"EvaluationPeriods":   {"1"},
		"Threshold":           {"80"},
		"ComparisonOperator":  {"GreaterThanThreshold"},
		"Unit":                {"Percent"},
	}
	putReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(putValues.Encode()))
	putReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putRec := httptest.NewRecorder()
	if !h.ServeOperation(putRec, putReq, putOp, putValues) {
		t.Fatal("expected PutMetricAlarm handled")
	}
	if putRec.Code != http.StatusOK {
		t.Fatalf("PutMetricAlarm status=%d body=%s", putRec.Code, putRec.Body.String())
	}

	descOp := contracts.QueryOperation{Name: "DescribeAlarms", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	descValues := url.Values{
		"Action":  {"DescribeAlarms"},
		"Version": {contracts.MonitoringAPIVersion},
	}
	descReq := httptest.NewRequest(http.MethodPost, "/", nil)
	descRec := httptest.NewRecorder()
	if !h.ServeOperation(descRec, descReq, descOp, descValues) {
		t.Fatal("expected DescribeAlarms handled")
	}
	body := descRec.Body.String()
	if descRec.Code != http.StatusOK || !strings.Contains(body, "cpu-high") || !strings.Contains(body, "INSUFFICIENT_DATA") {
		t.Fatalf("DescribeAlarms body=%s", body)
	}

	delOp := contracts.QueryOperation{Name: "DeleteAlarms", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	delValues := url.Values{
		"Action":              {"DeleteAlarms"},
		"Version":             {contracts.MonitoringAPIVersion},
		"AlarmNames.member.1": {"cpu-high"},
	}
	delReq := httptest.NewRequest(http.MethodPost, "/", nil)
	delRec := httptest.NewRecorder()
	if !h.ServeOperation(delRec, delReq, delOp, delValues) {
		t.Fatal("expected DeleteAlarms handled")
	}
	if delRec.Code != http.StatusOK {
		t.Fatalf("DeleteAlarms status=%d body=%s", delRec.Code, delRec.Body.String())
	}
}

func TestMonitoring_setAlarmState(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	putOp := contracts.QueryOperation{Name: "PutMetricAlarm", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	putValues := url.Values{
		"Action":             {"PutMetricAlarm"},
		"Version":            {contracts.MonitoringAPIVersion},
		"AlarmName":          {"manual-alarm"},
		"MetricName":         {"Errors"},
		"Namespace":          {"Simulith/Test"},
		"Statistic":          {"Sum"},
		"Period":             {"60"},
		"EvaluationPeriods":  {"1"},
		"Threshold":          {"1"},
		"ComparisonOperator": {"GreaterThanThreshold"},
	}
	putRec := httptest.NewRecorder()
	if !h.ServeOperation(putRec, httptest.NewRequest(http.MethodPost, "/", nil), putOp, putValues) {
		t.Fatal("expected PutMetricAlarm handled")
	}

	setOp := contracts.QueryOperation{Name: "SetAlarmState", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	setValues := url.Values{
		"Action":      {"SetAlarmState"},
		"Version":     {contracts.MonitoringAPIVersion},
		"AlarmName":   {"manual-alarm"},
		"StateValue":  {"ALARM"},
		"StateReason": {"Manual test transition"},
	}
	setRec := httptest.NewRecorder()
	if !h.ServeOperation(setRec, httptest.NewRequest(http.MethodPost, "/", nil), setOp, setValues) {
		t.Fatal("expected SetAlarmState handled")
	}
	if setRec.Code != http.StatusOK {
		t.Fatalf("SetAlarmState status=%d body=%s", setRec.Code, setRec.Body.String())
	}

	descOp := contracts.QueryOperation{Name: "DescribeAlarms", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	descValues := url.Values{
		"Action":              {"DescribeAlarms"},
		"Version":             {contracts.MonitoringAPIVersion},
		"AlarmNames.member.1": {"manual-alarm"},
	}
	descRec := httptest.NewRecorder()
	if !h.ServeOperation(descRec, httptest.NewRequest(http.MethodPost, "/", nil), descOp, descValues) {
		t.Fatal("expected DescribeAlarms handled")
	}
	body := descRec.Body.String()
	if !strings.Contains(body, "ALARM") || !strings.Contains(body, "Manual test transition") {
		t.Fatalf("DescribeAlarms after SetAlarmState body=%s", body)
	}

	missingOp := contracts.QueryOperation{Name: "SetAlarmState", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	missingValues := url.Values{
		"Action":      {"SetAlarmState"},
		"Version":     {contracts.MonitoringAPIVersion},
		"AlarmName":   {"missing-alarm"},
		"StateValue":  {"OK"},
		"StateReason": {"test"},
	}
	missingRec := httptest.NewRecorder()
	h.ServeOperation(missingRec, httptest.NewRequest(http.MethodPost, "/", nil), missingOp, missingValues)
	if missingRec.Code != http.StatusBadRequest || !strings.Contains(missingRec.Body.String(), "ResourceNotFound") {
		t.Fatalf("missing alarm status=%d body=%s", missingRec.Code, missingRec.Body.String())
	}
}

func TestMonitoring_put_list_getStatistics(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.QueryOperation{
		Name:           "PutMetricData",
		EndpointPrefix: "monitoring",
		APIVersion:     contracts.MonitoringAPIVersion,
	}
	ts := time.Now().UTC().UnixMilli()
	body := url.Values{
		"Action":                          {"PutMetricData"},
		"Version":                         {contracts.MonitoringAPIVersion},
		"Namespace":                       {"Simulith/Test"},
		"MetricData.member.1.MetricName":  {"Latency"},
		"MetricData.member.1.Value":       {"42"},
		"MetricData.member.1.Unit":        {"Milliseconds"},
		"MetricData.member.1.Timestamp":   {strconv.FormatInt(ts, 10)},
	}
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	if !h.ServeOperation(rec, req, op, body) {
		t.Fatal("expected PutMetricData handled")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("PutMetricData status=%d body=%s", rec.Code, rec.Body.String())
	}

	listOp := contracts.QueryOperation{Name: "ListMetrics", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	listValues := url.Values{
		"Action":    {"ListMetrics"},
		"Version":   {contracts.MonitoringAPIVersion},
		"Namespace": {"Simulith/Test"},
	}
	listReq := httptest.NewRequest(http.MethodPost, "/", nil)
	listRec := httptest.NewRecorder()
	if !h.ServeOperation(listRec, listReq, listOp, listValues) {
		t.Fatal("expected ListMetrics handled")
	}
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), "Latency") {
		t.Fatalf("ListMetrics body=%s", listRec.Body.String())
	}

	statOp := contracts.QueryOperation{Name: "GetMetricStatistics", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	statValues := url.Values{
		"Action":                {"GetMetricStatistics"},
		"Version":               {contracts.MonitoringAPIVersion},
		"Namespace":             {"Simulith/Test"},
		"MetricName":            {"Latency"},
		"StartTime":             {strconv.FormatInt(ts-60000, 10)},
		"EndTime":               {strconv.FormatInt(ts+60000, 10)},
		"Period":                {"60"},
		"Statistics.member.1":   {"Average"},
		"Statistics.member.2":   {"Sum"},
		"Statistics.member.3":   {"SampleCount"},
	}
	statReq := httptest.NewRequest(http.MethodPost, "/", nil)
	statRec := httptest.NewRecorder()
	if !h.ServeOperation(statRec, statReq, statOp, statValues) {
		t.Fatal("expected GetMetricStatistics handled")
	}
	if statRec.Code != http.StatusOK || !strings.Contains(statRec.Body.String(), "<Average>42</Average>") {
		t.Fatalf("GetMetricStatistics body=%s", statRec.Body.String())
	}
}

func TestMonitoring_putGetListDeleteDashboards(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	body := `{"widgets":[{"type":"text","x":0,"y":0,"width":24,"height":1,"properties":{"markdown":"# Demo"}}]}`

	putOp := contracts.QueryOperation{Name: "PutDashboard", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	putValues := url.Values{
		"Action":        {"PutDashboard"},
		"Version":       {contracts.MonitoringAPIVersion},
		"DashboardName": {"demo-dashboard"},
		"DashboardBody": {body},
	}
	putRec := httptest.NewRecorder()
	if !h.ServeOperation(putRec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(putValues.Encode())), putOp, putValues) {
		t.Fatal("expected PutDashboard handled")
	}
	if putRec.Code != http.StatusOK {
		t.Fatalf("PutDashboard status=%d body=%s", putRec.Code, putRec.Body.String())
	}

	getOp := contracts.QueryOperation{Name: "GetDashboard", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	getValues := url.Values{
		"Action":        {"GetDashboard"},
		"Version":       {contracts.MonitoringAPIVersion},
		"DashboardName": {"demo-dashboard"},
	}
	getRec := httptest.NewRecorder()
	if !h.ServeOperation(getRec, httptest.NewRequest(http.MethodPost, "/", nil), getOp, getValues) {
		t.Fatal("expected GetDashboard handled")
	}
	getBody := getRec.Body.String()
	if getRec.Code != http.StatusOK || !strings.Contains(getBody, "demo-dashboard") || !strings.Contains(getBody, "widgets") {
		t.Fatalf("GetDashboard body=%s", getBody)
	}

	listOp := contracts.QueryOperation{Name: "ListDashboards", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	listValues := url.Values{
		"Action":               {"ListDashboards"},
		"Version":              {contracts.MonitoringAPIVersion},
		"DashboardNamePrefix":  {"demo"},
	}
	listRec := httptest.NewRecorder()
	if !h.ServeOperation(listRec, httptest.NewRequest(http.MethodPost, "/", nil), listOp, listValues) {
		t.Fatal("expected ListDashboards handled")
	}
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), "demo-dashboard") {
		t.Fatalf("ListDashboards body=%s", listRec.Body.String())
	}

	delOp := contracts.QueryOperation{Name: "DeleteDashboards", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	delValues := url.Values{
		"Action":                   {"DeleteDashboards"},
		"Version":                  {contracts.MonitoringAPIVersion},
		"DashboardNames.member.1":  {"demo-dashboard"},
	}
	delRec := httptest.NewRecorder()
	if !h.ServeOperation(delRec, httptest.NewRequest(http.MethodPost, "/", nil), delOp, delValues) {
		t.Fatal("expected DeleteDashboards handled")
	}
	if delRec.Code != http.StatusOK {
		t.Fatalf("DeleteDashboards status=%d body=%s", delRec.Code, delRec.Body.String())
	}

	missingRec := httptest.NewRecorder()
	h.ServeOperation(missingRec, httptest.NewRequest(http.MethodPost, "/", nil), getOp, getValues)
	if missingRec.Code != http.StatusBadRequest || !strings.Contains(missingRec.Body.String(), "ResourceNotFound") {
		t.Fatalf("missing dashboard status=%d body=%s", missingRec.Code, missingRec.Body.String())
	}
}

func TestMonitoring_getMetricData(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	ts := time.Now().UTC().UnixMilli()

	putOp := contracts.QueryOperation{Name: "PutMetricData", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	putValues := url.Values{
		"Action":                         {"PutMetricData"},
		"Version":                        {contracts.MonitoringAPIVersion},
		"Namespace":                      {"Simulith/Test"},
		"MetricData.member.1.MetricName": {"Throughput"},
		"MetricData.member.1.Value":      {"88"},
		"MetricData.member.1.Timestamp":  {strconv.FormatInt(ts, 10)},
	}
	putReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(putValues.Encode()))
	putReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	putRec := httptest.NewRecorder()
	if !h.ServeOperation(putRec, putReq, putOp, putValues) {
		t.Fatal("expected PutMetricData handled")
	}

	getOp := contracts.QueryOperation{Name: "GetMetricData", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	getValues := url.Values{
		"Action":  {"GetMetricData"},
		"Version": {contracts.MonitoringAPIVersion},
		"StartTime": {strconv.FormatInt(ts-60000, 10)},
		"EndTime":   {strconv.FormatInt(ts+60000, 10)},
		"MetricDataQueries.member.1.Id":                          {"m1"},
		"MetricDataQueries.member.1.MetricStat.Metric.Namespace":   {"Simulith/Test"},
		"MetricDataQueries.member.1.MetricStat.Metric.MetricName":  {"Throughput"},
		"MetricDataQueries.member.1.MetricStat.Period":             {"60"},
		"MetricDataQueries.member.1.MetricStat.Stat":               {"Average"},
	}
	getReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(getValues.Encode()))
	getReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	getRec := httptest.NewRecorder()
	if !h.ServeOperation(getRec, getReq, getOp, getValues) {
		t.Fatal("expected GetMetricData handled")
	}
	body := getRec.Body.String()
	if getRec.Code != http.StatusOK {
		t.Fatalf("GetMetricData status=%d body=%s", getRec.Code, body)
	}
	if !strings.Contains(body, "<Id>m1</Id>") || !strings.Contains(body, "<StatusCode>Complete</StatusCode>") {
		t.Fatalf("GetMetricData body=%s", body)
	}
	if !strings.Contains(body, "<member>88</member>") {
		t.Fatalf("expected value 88 in GetMetricData body=%s", body)
	}
}
