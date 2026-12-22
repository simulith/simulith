package monitoring

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

const defaultAccountID = "000000000000"

// Handler serves CloudWatch Metrics and Alarms operations over AWS Query protocol.
type Handler struct {
	Store      state.CloudWatchMetricsStore
	Alarms     state.CloudWatchAlarmsStore
	Dashboards state.CloudWatchDashboardsStore
	SNS        SNSPublisher
	Region     string
	AccountID  string
}

// NewHandler builds a CloudWatch monitoring handler.
func NewHandler(store interface {
	state.CloudWatchMetricsStore
	state.CloudWatchAlarmsStore
	state.CloudWatchDashboardsStore
}, region, accountID string) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	return &Handler{Store: store, Alarms: store, Dashboards: store, Region: region, AccountID: accountID}
}

// ServeOperation handles supported monitoring Query operations.
func (h *Handler) ServeOperation(w http.ResponseWriter, r *http.Request, op contracts.QueryOperation, values url.Values) bool {
	ctx := r.Context()
	switch op.Name {
	case "PutMetricData":
		h.putMetricData(ctx, w, values)
		return true
	case "ListMetrics":
		h.listMetrics(ctx, w, values)
		return true
	case "GetMetricStatistics":
		h.getMetricStatistics(ctx, w, values)
		return true
	case "GetMetricData":
		h.getMetricData(ctx, w, values)
		return true
	case "PutMetricAlarm":
		h.putMetricAlarm(ctx, w, values)
		return true
	case "DescribeAlarms":
		h.describeAlarms(ctx, w, values)
		return true
	case "DeleteAlarms":
		h.deleteAlarms(ctx, w, values)
		return true
	case "SetAlarmState":
		h.setAlarmState(ctx, w, values)
		return true
	case "PutDashboard":
		h.putDashboard(ctx, w, values)
		return true
	case "GetDashboard":
		h.getDashboard(ctx, w, values)
		return true
	case "ListDashboards":
		h.listDashboards(ctx, w, values)
		return true
	case "DeleteDashboards":
		h.deleteDashboards(ctx, w, values)
		return true
	default:
		return false
	}
}

func (h *Handler) putMetricAlarm(ctx context.Context, w http.ResponseWriter, values url.Values) {
	alarm, err := parsePutMetricAlarm(values)
	if err != nil {
		writeMonitoringError(w, err)
		return
	}
	if err := h.Alarms.PutMetricAlarm(ctx, alarm); err != nil {
		writeMonitoringError(w, err)
		return
	}
	h.evaluateAlarmsForMetric(ctx, alarm.Namespace, alarm.MetricName, alarm.DimensionsJSON)
	queryresp.WriteMonitoringEmpty(w, "PutMetricAlarm")
}

func (h *Handler) describeAlarms(ctx context.Context, w http.ResponseWriter, values url.Values) {
	names := parseDescribeAlarmNames(values)
	rows, err := h.Alarms.DescribeAlarms(ctx, names)
	if err != nil {
		writeMonitoringError(w, err)
		return
	}
	out := make([]queryresp.MetricAlarmSummary, 0, len(rows))
	for _, row := range rows {
		dims := dimensionsFromJSON(row.DimensionsJSON)
		payload := make([]queryresp.NamedValue, 0, len(dims))
		for _, d := range dims {
			payload = append(payload, queryresp.NamedValue{Name: d.Name, Value: d.Value})
		}
		out = append(out, queryresp.MetricAlarmSummary{
			AlarmName:               row.AlarmName,
			AlarmARN:                h.alarmARN(row.AlarmName),
			AlarmDescription:        row.AlarmDescription,
			ActionsEnabled:          row.ActionsEnabled,
			OKActions:               queryresp.ActionsFromJSON(row.OKActionsJSON),
			AlarmActions:            queryresp.ActionsFromJSON(row.AlarmActionsJSON),
			InsufficientDataActions: queryresp.ActionsFromJSON(row.InsufficientDataActionsJSON),
			StateValue:              row.StateValue,
			StateReason:             row.StateReason,
			StateUpdatedMs:          row.StateUpdatedMs,
			MetricName:              row.MetricName,
			Namespace:               row.Namespace,
			Statistic:               row.Statistic,
			Dimensions:              payload,
			Period:                  row.Period,
			EvaluationPeriods:       row.EvaluationPeriods,
			DatapointsToAlarm:       effectiveDatapointsToAlarm(row),
			Threshold:               row.Threshold,
			ComparisonOperator:      row.ComparisonOperator,
			TreatMissingData:        row.TreatMissingData,
			Unit:                    row.Unit,
		})
	}
	queryresp.WriteMonitoringDescribeAlarms(w, out)
}

func (h *Handler) setAlarmState(ctx context.Context, w http.ResponseWriter, values url.Values) {
	name, stateValue, reason, err := parseSetAlarmState(values)
	if err != nil {
		writeMonitoringError(w, err)
		return
	}
	rows, err := h.Alarms.DescribeAlarms(ctx, []string{name})
	if err != nil {
		writeMonitoringError(w, err)
		return
	}
	if len(rows) == 0 {
		queryresp.WriteMonitoringError(w, queryresp.SenderFault("ResourceNotFound", "Alarm "+name+" not found"))
		return
	}
	if err := h.applyAlarmStateTransition(ctx, rows[0], stateValue, reason); err != nil {
		writeMonitoringError(w, err)
		return
	}
	queryresp.WriteMonitoringEmpty(w, "SetAlarmState")
}

func (h *Handler) deleteAlarms(ctx context.Context, w http.ResponseWriter, values url.Values) {
	names, err := parseDeleteAlarmNames(values)
	if err != nil {
		writeMonitoringError(w, err)
		return
	}
	if err := h.Alarms.DeleteAlarms(ctx, names); err != nil {
		writeMonitoringError(w, err)
		return
	}
	queryresp.WriteMonitoringEmpty(w, "DeleteAlarms")
}

func (h *Handler) alarmARN(name string) string {
	return "arn:aws:cloudwatch:" + h.Region + ":" + h.AccountID + ":alarm:" + name
}

func (h *Handler) dashboardARN(name string) string {
	return "arn:aws:cloudwatch:" + h.Region + ":" + h.AccountID + ":dashboard/" + name
}

func (h *Handler) putDashboard(ctx context.Context, w http.ResponseWriter, values url.Values) {
	name, body, err := parsePutDashboard(values)
	if err != nil {
		writeMonitoringError(w, err)
		return
	}
	now := time.Now().UTC().UnixMilli()
	if err := h.Dashboards.PutDashboard(ctx, state.StoredCloudWatchDashboard{
		DashboardName:  name,
		DashboardBody:  body,
		LastModifiedMs: now,
	}); err != nil {
		writeMonitoringError(w, err)
		return
	}
	queryresp.WriteMonitoringEmpty(w, "PutDashboard")
}

func (h *Handler) getDashboard(ctx context.Context, w http.ResponseWriter, values url.Values) {
	name, err := parseGetDashboardName(values)
	if err != nil {
		writeMonitoringError(w, err)
		return
	}
	row, err := h.Dashboards.GetDashboard(ctx, name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			queryresp.WriteMonitoringError(w, queryresp.SenderFault("ResourceNotFound", "Dashboard "+name+" does not exist"))
			return
		}
		writeMonitoringError(w, err)
		return
	}
	queryresp.WriteMonitoringGetDashboard(w, queryresp.DashboardDetail{
		DashboardName:  row.DashboardName,
		DashboardARN:   h.dashboardARN(row.DashboardName),
		DashboardBody:  row.DashboardBody,
		LastModifiedMs: row.LastModifiedMs,
	})
}

func (h *Handler) listDashboards(ctx context.Context, w http.ResponseWriter, values url.Values) {
	prefix := parseListDashboardsPrefix(values)
	rows, err := h.Dashboards.ListDashboards(ctx, prefix)
	if err != nil {
		writeMonitoringError(w, err)
		return
	}
	out := make([]queryresp.DashboardSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, queryresp.DashboardSummary{
			DashboardName:  row.DashboardName,
			DashboardARN:   h.dashboardARN(row.DashboardName),
			LastModifiedMs: row.LastModifiedMs,
			Size:           len(row.DashboardBody),
		})
	}
	queryresp.WriteMonitoringListDashboards(w, out)
}

func (h *Handler) deleteDashboards(ctx context.Context, w http.ResponseWriter, values url.Values) {
	names, err := parseDeleteDashboardNames(values)
	if err != nil {
		writeMonitoringError(w, err)
		return
	}
	if err := h.Dashboards.DeleteDashboards(ctx, names); err != nil {
		writeMonitoringError(w, err)
		return
	}
	queryresp.WriteMonitoringEmpty(w, "DeleteDashboards")
}

func (h *Handler) putMetricData(ctx context.Context, w http.ResponseWriter, values url.Values) {
	points, err := parseMetricData(values)
	if err != nil {
		writeMonitoringError(w, err)
		return
	}
	if err := h.Store.PutMetricDatapoints(ctx, points); err != nil {
		writeMonitoringError(w, err)
		return
	}
	for _, key := range metricKeysFromDatapoints(points) {
		h.evaluateAlarmsForMetric(ctx, key.namespace, key.metricName, key.dimensionsJSON)
	}
	queryresp.WriteMonitoringEmpty(w, "PutMetricData")
}

func (h *Handler) listMetrics(ctx context.Context, w http.ResponseWriter, values url.Values) {
	namespace, metricName, dimensions, err := parseListMetricsFilters(values)
	if err != nil {
		writeMonitoringError(w, err)
		return
	}
	rows, err := h.Store.ListMetrics(ctx, namespace, metricName, dimensions)
	if err != nil {
		writeMonitoringError(w, err)
		return
	}
	out := make([]queryresp.MetricSummary, 0, len(rows))
	for _, row := range rows {
		dims := dimensionsFromJSON(row.DimensionsJSON)
		payload := make([]queryresp.NamedValue, 0, len(dims))
		for _, d := range dims {
			payload = append(payload, queryresp.NamedValue{Name: d.Name, Value: d.Value})
		}
		out = append(out, queryresp.MetricSummary{
			Namespace:  row.Namespace,
			MetricName: row.MetricName,
			Dimensions: payload,
		})
	}
	queryresp.WriteMonitoringListMetrics(w, out)
}

func (h *Handler) getMetricData(ctx context.Context, w http.ResponseWriter, values url.Values) {
	startMs, endMs, queries, err := parseGetMetricDataInput(values)
	if err != nil {
		writeMonitoringError(w, err)
		return
	}
	out := make([]queryresp.MetricDataResult, 0, len(queries))
	for _, q := range queries {
		raw, err := h.Store.GetMetricStatistics(
			ctx,
			q.Namespace,
			q.MetricName,
			q.DimensionsJSON,
			startMs,
			endMs,
			q.Period,
			[]string{q.Stat},
		)
		if err != nil {
			writeMonitoringError(w, err)
			return
		}
		result := queryresp.MetricDataResult{
			ID:         q.ID,
			Label:      q.MetricName,
			StatusCode: "Complete",
		}
		for _, dp := range raw {
			ts, ok := dp["Timestamp"].(int64)
			if !ok {
				continue
			}
			value, ok := metricStatValue(dp, q.Stat)
			if !ok {
				continue
			}
			result.Timestamps = append(result.Timestamps, ts)
			result.Values = append(result.Values, value)
		}
		out = append(out, result)
	}
	queryresp.WriteMonitoringGetMetricData(w, out)
}

func (h *Handler) getMetricStatistics(ctx context.Context, w http.ResponseWriter, values url.Values) {
	namespace, metricName, dimensionsJSON, startMs, endMs, periodSec, statistics, err := parseGetMetricStatisticsInput(values)
	if err != nil {
		writeMonitoringError(w, err)
		return
	}
	raw, err := h.Store.GetMetricStatistics(ctx, namespace, metricName, dimensionsJSON, startMs, endMs, periodSec, statistics)
	if err != nil {
		writeMonitoringError(w, err)
		return
	}
	dps := make([]queryresp.MetricDatapoint, 0, len(raw))
	for _, item := range raw {
		dp := queryresp.MetricDatapoint{
			Unit: "None",
		}
		if ts, ok := item["Timestamp"].(int64); ok {
			dp.Timestamp = ts
		}
		if unit, ok := item["Unit"].(string); ok {
			dp.Unit = unit
		}
		if v, ok := item["Average"].(float64); ok {
			dp.Average = &v
		}
		if v, ok := item["Sum"].(float64); ok {
			dp.Sum = &v
		}
		if v, ok := item["SampleCount"].(float64); ok {
			dp.SampleCount = &v
		}
		if v, ok := item["Minimum"].(float64); ok {
			dp.Minimum = &v
		}
		if v, ok := item["Maximum"].(float64); ok {
			dp.Maximum = &v
		}
		dps = append(dps, dp)
	}
	label := metricName
	queryresp.WriteMonitoringGetMetricStatistics(w, label, dps)
}

func writeMonitoringError(w http.ResponseWriter, err error) {
	var ve *validationError
	if errors.As(err, &ve) {
		queryresp.WriteMonitoringError(w, queryresp.SenderFault("InvalidParameterValue", ve.msg))
		return
	}
	queryresp.WriteMonitoringError(w, queryresp.SenderFault("InternalError", "failed to process request"))
}
