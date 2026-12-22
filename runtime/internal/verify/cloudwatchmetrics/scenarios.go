package cloudwatchmetrics

import (
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "put-list-metrics", run: scenarioPutListMetrics},
	{name: "get-metric-statistics", run: scenarioGetMetricStatistics},
	{name: "get-metric-data", run: scenarioGetMetricData},
}

func putMetricInput(namespace, metricName string, value float64, ts time.Time) *cloudwatch.PutMetricDataInput {
	return &cloudwatch.PutMetricDataInput{
		Namespace: aws.String(namespace),
		MetricData: []types.MetricDatum{
			{
				MetricName: aws.String(metricName),
				Value:      aws.Float64(value),
				Unit:       types.StandardUnitMilliseconds,
				Timestamp:  aws.Time(ts),
			},
		},
	}
}

func scenarioPutListMetrics(env *env) error {
	namespace := env.namespace("list")
	metricName := env.metricName("list")
	value := 42.0
	ts := time.Now().UTC().Truncate(time.Second)

	if _, err := env.sim.PutMetricData(env.ctx, putMetricInput(namespace, metricName, value, ts)); err != nil {
		return fmt.Errorf("simulith put metric data: %w", err)
	}

	simList, err := env.sim.ListMetrics(env.ctx, &cloudwatch.ListMetricsInput{
		Namespace: aws.String(namespace),
	})
	if err != nil {
		return fmt.Errorf("simulith list metrics: %w", err)
	}
	if !metricInList(simList.Metrics, namespace, metricName) {
		return fmt.Errorf("simulith: metric %q not in ListMetrics", metricName)
	}
	simListSnapshot := simList

	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.PutMetricData(env.ctx, putMetricInput(namespace, metricName, value, ts)); err != nil {
		return fmt.Errorf("aws put metric data: %w", err)
	}

	awsList, err := env.aws.ListMetrics(env.ctx, &cloudwatch.ListMetricsInput{
		Namespace: aws.String(namespace),
	})
	if err != nil {
		return fmt.Errorf("aws list metrics: %w", err)
	}
	return compareOutputs(awsList, simListSnapshot)
}

func scenarioGetMetricStatistics(env *env) error {
	namespace := env.namespace("stats")
	metricName := env.metricName("stats")
	value := 99.0
	ts := time.Now().UTC().Truncate(time.Second)

	if _, err := env.sim.PutMetricData(env.ctx, putMetricInput(namespace, metricName, value, ts)); err != nil {
		return fmt.Errorf("simulith put metric data: %w", err)
	}

	statIn := statisticsInput(namespace, metricName, ts)
	simStats, err := env.sim.GetMetricStatistics(env.ctx, statIn)
	if err != nil {
		return fmt.Errorf("simulith get metric statistics: %w", err)
	}
	if len(simStats.Datapoints) == 0 {
		return fmt.Errorf("simulith: expected datapoints in GetMetricStatistics")
	}
	if simStats.Datapoints[0].Average == nil || aws.ToFloat64(simStats.Datapoints[0].Average) != value {
		return fmt.Errorf("simulith: expected Average=%v, got %v", value, aws.ToFloat64(simStats.Datapoints[0].Average))
	}
	simStatsSnapshot := simStats

	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.PutMetricData(env.ctx, putMetricInput(namespace, metricName, value, ts)); err != nil {
		return fmt.Errorf("aws put metric data: %w", err)
	}

	awsStats, err := pollAWSMetricStatistics(env, statIn)
	if err != nil {
		return err
	}
	return compareOutputs(awsStats, simStatsSnapshot)
}

func scenarioGetMetricData(env *env) error {
	namespace := env.namespace("gmd")
	metricName := env.metricName("gmd")
	value := 77.0
	ts := time.Now().UTC().Truncate(time.Second)

	if _, err := env.sim.PutMetricData(env.ctx, putMetricInput(namespace, metricName, value, ts)); err != nil {
		return fmt.Errorf("simulith put metric data: %w", err)
	}

	start := ts.Add(-5 * time.Minute)
	end := ts.Add(5 * time.Minute)
	out, err := env.sim.GetMetricData(env.ctx, &cloudwatch.GetMetricDataInput{
		StartTime: aws.Time(start),
		EndTime:   aws.Time(end),
		MetricDataQueries: []types.MetricDataQuery{
			{
				Id: aws.String("m1"),
				MetricStat: &types.MetricStat{
					Metric: &types.Metric{
						Namespace:  aws.String(namespace),
						MetricName: aws.String(metricName),
					},
					Period: aws.Int32(60),
					Stat:   aws.String("Average"),
				},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("simulith get metric data: %w", err)
	}
	if len(out.MetricDataResults) != 1 {
		return fmt.Errorf("simulith: expected 1 metric data result, got %d", len(out.MetricDataResults))
	}
	result := out.MetricDataResults[0]
	if aws.ToString(result.Id) != "m1" || result.StatusCode != types.StatusCodeComplete {
		return fmt.Errorf("simulith: unexpected result id/status: %+v", result)
	}
	if len(result.Values) == 0 || result.Values[0] != value {
		return fmt.Errorf("simulith: expected value %v, got %+v", value, result.Values)
	}
	return nil
}

func statisticsInput(namespace, metricName string, ts time.Time) *cloudwatch.GetMetricStatisticsInput {
	start := ts.Add(-5 * time.Minute)
	end := ts.Add(5 * time.Minute)
	return &cloudwatch.GetMetricStatisticsInput{
		Namespace:  aws.String(namespace),
		MetricName:   aws.String(metricName),
		StartTime:    aws.Time(start),
		EndTime:      aws.Time(end),
		Period:       aws.Int32(60),
		Statistics:   []types.Statistic{types.StatisticAverage, types.StatisticSum, types.StatisticSampleCount},
	}
}

func pollAWSMetricStatistics(env *env, in *cloudwatch.GetMetricStatisticsInput) (*cloudwatch.GetMetricStatisticsOutput, error) {
	var lastErr error
	for attempt := 0; attempt < 6; attempt++ {
		if attempt > 0 {
			select {
			case <-env.ctx.Done():
				return nil, env.ctx.Err()
			case <-time.After(5 * time.Second):
			}
		}
		out, err := env.aws.GetMetricStatistics(env.ctx, in)
		if err != nil {
			lastErr = fmt.Errorf("aws get metric statistics: %w", err)
			continue
		}
		if len(out.Datapoints) > 0 {
			return out, nil
		}
		lastErr = fmt.Errorf("aws: no datapoints yet (attempt %d)", attempt+1)
	}
	return nil, lastErr
}

func metricInList(metrics []types.Metric, namespace, metricName string) bool {
	for _, m := range metrics {
		if aws.ToString(m.Namespace) == namespace && aws.ToString(m.MetricName) == metricName {
			return true
		}
	}
	return false
}

func compareOutputs(awsOut, simOut any) error {
	awsJSON, err := compare.MarshalOutput(awsOut)
	if err != nil {
		return fmt.Errorf("marshal aws output: %w", err)
	}
	simJSON, err := compare.MarshalOutput(simOut)
	if err != nil {
		return fmt.Errorf("marshal simulith output: %w", err)
	}
	ok, diff, detail := compare.EqualCloudWatchMetricsWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
