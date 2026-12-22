package monitoring

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

// SNSPublisher publishes messages to SNS topics (alarm action target).
type SNSPublisher interface {
	PublishToTopicARN(ctx context.Context, topicARN, subject, message string) (string, error)
}

func (h *Handler) dispatchAlarmActions(ctx context.Context, alarm state.StoredCloudWatchAlarm, oldState, newState, reason string) {
	if h.SNS == nil || !alarm.ActionsEnabled || oldState == newState {
		return
	}
	actionsJSON := actionsJSONForState(alarm, newState)
	actions := queryresp.ActionsFromJSON(actionsJSON)
	if len(actions) == 0 {
		return
	}
	subject := alarmNotificationSubject(newState, alarm.AlarmName)
	body := buildAlarmNotificationJSON(h, alarm, oldState, newState, reason)
	for _, arn := range actions {
		if !isSNSTopicARN(arn) {
			continue
		}
		_, _ = h.SNS.PublishToTopicARN(ctx, arn, subject, body)
	}
}

func actionsJSONForState(alarm state.StoredCloudWatchAlarm, stateValue string) string {
	switch stateValue {
	case "ALARM":
		return alarm.AlarmActionsJSON
	case "OK":
		return alarm.OKActionsJSON
	case "INSUFFICIENT_DATA":
		return alarm.InsufficientDataActionsJSON
	default:
		return "[]"
	}
}

func isSNSTopicARN(arn string) bool {
	return strings.HasPrefix(strings.TrimSpace(arn), "arn:aws:sns:")
}

func alarmNotificationSubject(stateValue, alarmName string) string {
	return stateValue + ": \"" + alarmName + "\""
}

func buildAlarmNotificationJSON(h *Handler, alarm state.StoredCloudWatchAlarm, oldState, newState, reason string) string {
	region := h.Region
	if region == "" {
		region = "us-east-1"
	}
	accountID := h.AccountID
	if accountID == "" {
		accountID = defaultAccountID
	}
	payload := map[string]any{
		"AlarmName":        alarm.AlarmName,
		"AlarmDescription": alarm.AlarmDescription,
		"AWSAccountId":     accountID,
		"NewStateValue":    newState,
		"OldStateValue":    oldState,
		"NewStateReason":   reason,
		"StateChangeTime":  time.Now().UTC().Format(time.RFC3339),
		"Region":           region,
		"AlarmArn":         h.alarmARN(alarm.AlarmName),
		"Trigger": map[string]any{
			"MetricName":         alarm.MetricName,
			"Namespace":          alarm.Namespace,
			"Statistic":          alarm.Statistic,
			"Period":             alarm.Period,
			"EvaluationPeriods":  alarm.EvaluationPeriods,
			"ComparisonOperator": alarm.ComparisonOperator,
			"Threshold":          alarm.Threshold,
		},
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return "{}"
	}
	return string(b)
}
