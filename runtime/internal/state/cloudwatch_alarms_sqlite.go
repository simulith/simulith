package state

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

const putMetricAlarmSQL = `
INSERT INTO cloudwatch_alarms (
	alarm_name, alarm_description, actions_enabled,
	ok_actions_json, alarm_actions_json, insufficient_data_actions_json,
	state_value, state_reason, state_updated_ms,
	metric_name, namespace, statistic, dimensions_json,
	period, evaluation_periods, datapoints_to_alarm, threshold, comparison_operator,
	treat_missing_data, unit
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(alarm_name) DO UPDATE SET
	alarm_description = excluded.alarm_description,
	actions_enabled = excluded.actions_enabled,
	ok_actions_json = excluded.ok_actions_json,
	alarm_actions_json = excluded.alarm_actions_json,
	insufficient_data_actions_json = excluded.insufficient_data_actions_json,
	state_value = excluded.state_value,
	state_reason = excluded.state_reason,
	state_updated_ms = excluded.state_updated_ms,
	metric_name = excluded.metric_name,
	namespace = excluded.namespace,
	statistic = excluded.statistic,
	dimensions_json = excluded.dimensions_json,
	period = excluded.period,
	evaluation_periods = excluded.evaluation_periods,
	datapoints_to_alarm = excluded.datapoints_to_alarm,
	threshold = excluded.threshold,
	comparison_operator = excluded.comparison_operator,
	treat_missing_data = excluded.treat_missing_data,
	unit = excluded.unit
`

func (s *SQLiteStore) PutMetricAlarm(ctx context.Context, alarm StoredCloudWatchAlarm) error {
	_, err := s.db.ExecContext(ctx, putMetricAlarmSQL,
		alarm.AlarmName,
		alarm.AlarmDescription,
		boolToInt(alarm.ActionsEnabled),
		alarm.OKActionsJSON,
		alarm.AlarmActionsJSON,
		alarm.InsufficientDataActionsJSON,
		alarm.StateValue,
		alarm.StateReason,
		alarm.StateUpdatedMs,
		alarm.MetricName,
		alarm.Namespace,
		alarm.Statistic,
		alarm.DimensionsJSON,
		alarm.Period,
		alarm.EvaluationPeriods,
		alarm.DatapointsToAlarm,
		alarm.Threshold,
		alarm.ComparisonOperator,
		alarm.TreatMissingData,
		alarm.Unit,
	)
	return err
}

func (s *SQLiteStore) DescribeAlarms(ctx context.Context, alarmNames []string) ([]StoredCloudWatchAlarm, error) {
	var (
		rows *sql.Rows
		err  error
	)
	if len(alarmNames) == 0 {
		rows, err = s.db.QueryContext(ctx, describeAlarmsSQL+" ORDER BY alarm_name")
	} else {
		placeholders := make([]string, len(alarmNames))
		args := make([]any, len(alarmNames))
		for i, name := range alarmNames {
			placeholders[i] = "?"
			args[i] = name
		}
		q := fmt.Sprintf(describeAlarmsSQL+" WHERE alarm_name IN (%s) ORDER BY alarm_name", strings.Join(placeholders, ","))
		rows, err = s.db.QueryContext(ctx, q, args...)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCloudWatchAlarms(rows)
}

const describeAlarmsSQL = `
SELECT
	alarm_name, alarm_description, actions_enabled,
	ok_actions_json, alarm_actions_json, insufficient_data_actions_json,
	state_value, state_reason, state_updated_ms,
	metric_name, namespace, statistic, dimensions_json,
	period, evaluation_periods, datapoints_to_alarm, threshold, comparison_operator,
	treat_missing_data, unit
FROM cloudwatch_alarms
`

func scanCloudWatchAlarms(rows *sql.Rows) ([]StoredCloudWatchAlarm, error) {
	var out []StoredCloudWatchAlarm
	for rows.Next() {
		var item StoredCloudWatchAlarm
		var actionsEnabled int
		if err := rows.Scan(
			&item.AlarmName,
			&item.AlarmDescription,
			&actionsEnabled,
			&item.OKActionsJSON,
			&item.AlarmActionsJSON,
			&item.InsufficientDataActionsJSON,
			&item.StateValue,
			&item.StateReason,
			&item.StateUpdatedMs,
			&item.MetricName,
			&item.Namespace,
			&item.Statistic,
			&item.DimensionsJSON,
			&item.Period,
			&item.EvaluationPeriods,
			&item.DatapointsToAlarm,
			&item.Threshold,
			&item.ComparisonOperator,
			&item.TreatMissingData,
			&item.Unit,
		); err != nil {
			return nil, err
		}
		item.ActionsEnabled = actionsEnabled != 0
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) UpdateAlarmState(ctx context.Context, alarmName, stateValue, stateReason string, stateUpdatedMs int64) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE cloudwatch_alarms
SET state_value = ?, state_reason = ?, state_updated_ms = ?
WHERE alarm_name = ?`, stateValue, stateReason, stateUpdatedMs, alarmName)
	return err
}

func (s *SQLiteStore) DeleteAlarms(ctx context.Context, alarmNames []string) error {
	if len(alarmNames) == 0 {
		return nil
	}
	placeholders := make([]string, len(alarmNames))
	args := make([]any, len(alarmNames))
	for i, name := range alarmNames {
		placeholders[i] = "?"
		args[i] = name
	}
	q := fmt.Sprintf(`DELETE FROM cloudwatch_alarms WHERE alarm_name IN (%s)`, strings.Join(placeholders, ","))
	_, err := s.db.ExecContext(ctx, q, args...)
	return err
}

func (s *SQLiteStore) ClearCloudWatchAlarms(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM cloudwatch_alarms`)
	return err
}
