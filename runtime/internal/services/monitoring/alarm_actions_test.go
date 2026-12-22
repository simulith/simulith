package monitoring_test

import (
	"context"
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
	"github.com/simulith/simulith/runtime/internal/services/sns"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testHandlerWithSNS(t *testing.T) (*monitoring.Handler, state.SNSStore) {
	t.Helper()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	snsHandler := sns.NewHandler(store, "us-east-1", "")
	h := monitoring.NewHandler(store, "us-east-1", "")
	h.SNS = snsHandler
	return h, store
}

func TestMonitoring_alarmSNSAction_onTransitionToAlarm(t *testing.T) {
	t.Parallel()
	h, store := testHandlerWithSNS(t)
	ctx := context.Background()
	topicARN := sns.TopicARN("us-east-1", "000000000000", "alarm-demo")
	if err := store.CreateTopic(ctx, "alarm-demo", topicARN, time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatalf("CreateTopic: %v", err)
	}

	now := time.Now().UTC().UnixMilli()
	putAlarmOp := contracts.QueryOperation{Name: "PutMetricAlarm", EndpointPrefix: "monitoring", APIVersion: contracts.MonitoringAPIVersion}
	putAlarmValues := url.Values{
		"Action":                    {"PutMetricAlarm"},
		"Version":                   {contracts.MonitoringAPIVersion},
		"AlarmName":                 {"cpu-high-sns"},
		"MetricName":                {"CPUUtilization"},
		"Namespace":                 {"Simulith/Test"},
		"Statistic":                 {"Average"},
		"Period":                    {"60"},
		"EvaluationPeriods":         {"1"},
		"Threshold":                 {"80"},
		"ComparisonOperator":        {"GreaterThanThreshold"},
		"AlarmActions.member.1":     {topicARN},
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

	msgs, err := store.ListMessagesByTopicARN(ctx, topicARN)
	if err != nil {
		t.Fatalf("ListMessagesByTopicARN: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("expected 1 SNS message, got %d", len(msgs))
	}
	if msgs[0].Subject != `ALARM: "cpu-high-sns"` {
		t.Fatalf("unexpected subject: %q", msgs[0].Subject)
	}
	if !strings.Contains(msgs[0].Body, `"NewStateValue":"ALARM"`) {
		t.Fatalf("expected ALARM payload, body=%s", msgs[0].Body)
	}
}
