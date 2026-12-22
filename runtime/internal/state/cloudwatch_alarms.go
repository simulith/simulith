package state

import "context"

// StoredCloudWatchAlarm is a persisted metric alarm definition.
type StoredCloudWatchAlarm struct {
	AlarmName                   string
	AlarmDescription            string
	ActionsEnabled              bool
	OKActionsJSON               string
	AlarmActionsJSON            string
	InsufficientDataActionsJSON string
	StateValue                  string
	StateReason                 string
	StateUpdatedMs              int64
	MetricName                  string
	Namespace                   string
	Statistic                   string
	DimensionsJSON              string
	Period                      int
	EvaluationPeriods           int
	DatapointsToAlarm           int
	Threshold                   float64
	ComparisonOperator          string
	TreatMissingData            string
	Unit                        string
}

// CloudWatchAlarmsStore persists CloudWatch metric alarms.
type CloudWatchAlarmsStore interface {
	PutMetricAlarm(ctx context.Context, alarm StoredCloudWatchAlarm) error
	DescribeAlarms(ctx context.Context, alarmNames []string) ([]StoredCloudWatchAlarm, error)
	UpdateAlarmState(ctx context.Context, alarmName, stateValue, stateReason string, stateUpdatedMs int64) error
	DeleteAlarms(ctx context.Context, alarmNames []string) error
	ClearCloudWatchAlarms(ctx context.Context) error
}
