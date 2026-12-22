package cloudwatchalarms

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
	{name: "put-describe-alarms", run: scenarioPutDescribeAlarms},
	{name: "delete-alarms", run: scenarioDeleteAlarms},
	{name: "alarm-evaluation", run: scenarioAlarmEvaluation},
	{name: "alarm-eval-depth", run: scenarioAlarmEvalDepth},
}

func putAlarmInput(alarmName, namespace, metricName string) *cloudwatch.PutMetricAlarmInput {
	return &cloudwatch.PutMetricAlarmInput{
		AlarmName:          aws.String(alarmName),
		MetricName:         aws.String(metricName),
		Namespace:          aws.String(namespace),
		Statistic:          types.StatisticAverage,
		Period:             aws.Int32(60),
		EvaluationPeriods:  aws.Int32(1),
		Threshold:          aws.Float64(80),
		ComparisonOperator: types.ComparisonOperatorGreaterThanThreshold,
	}
}

func scenarioPutDescribeAlarms(env *env) error {
	alarmName := env.alarmName("describe")
	namespace := env.namespace("describe")
	metricName := env.metricName("describe")
	defer env.cleanupAWSAlarm(alarmName)

	if _, err := env.sim.PutMetricAlarm(env.ctx, putAlarmInput(alarmName, namespace, metricName)); err != nil {
		return fmt.Errorf("simulith put metric alarm: %w", err)
	}

	simDesc, err := env.sim.DescribeAlarms(env.ctx, &cloudwatch.DescribeAlarmsInput{
		AlarmNames: []string{alarmName},
	})
	if err != nil {
		return fmt.Errorf("simulith describe alarms: %w", err)
	}
	if !alarmInList(simDesc.MetricAlarms, alarmName) {
		return fmt.Errorf("simulith: alarm %q not in DescribeAlarms", alarmName)
	}
	simDescSnapshot := simDesc

	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.PutMetricAlarm(env.ctx, putAlarmInput(alarmName, namespace, metricName)); err != nil {
		return fmt.Errorf("aws put metric alarm: %w", err)
	}
	env.registerAWSAlarm(alarmName)

	awsDesc, err := env.aws.DescribeAlarms(env.ctx, &cloudwatch.DescribeAlarmsInput{
		AlarmNames: []string{alarmName},
	})
	if err != nil {
		return fmt.Errorf("aws describe alarms: %w", err)
	}
	return compareOutputs(awsDesc, simDescSnapshot)
}

func scenarioAlarmEvaluation(env *env) error {
	alarmName := env.alarmName("eval")
	namespace := env.namespace("eval")
	metricName := env.metricName("eval")
	defer env.cleanupAWSAlarm(alarmName)

	if _, err := env.sim.PutMetricAlarm(env.ctx, putAlarmInput(alarmName, namespace, metricName)); err != nil {
		return fmt.Errorf("simulith put metric alarm: %w", err)
	}

	ts := time.Now().UTC()
	if _, err := env.sim.PutMetricData(env.ctx, &cloudwatch.PutMetricDataInput{
		Namespace: aws.String(namespace),
		MetricData: []types.MetricDatum{
			{
				MetricName: aws.String(metricName),
				Timestamp:  aws.Time(ts),
				Value:      aws.Float64(95),
				Unit:       types.StandardUnitCount,
			},
		},
	}); err != nil {
		return fmt.Errorf("simulith put metric data: %w", err)
	}

	simDesc, err := env.sim.DescribeAlarms(env.ctx, &cloudwatch.DescribeAlarmsInput{
		AlarmNames: []string{alarmName},
	})
	if err != nil {
		return fmt.Errorf("simulith describe alarms: %w", err)
	}
	for _, a := range simDesc.MetricAlarms {
		if aws.ToString(a.AlarmName) == alarmName && a.StateValue != types.StateValueAlarm {
			return fmt.Errorf("simulith: expected ALARM state, got %s", a.StateValue)
		}
	}
	return nil
}

func scenarioAlarmEvalDepth(env *env) error {
	alarmName := env.alarmName("eval-depth")
	namespace := env.namespace("eval-depth")
	metricName := env.metricName("eval-depth")
	defer env.cleanupAWSAlarm(alarmName)

	if _, err := env.sim.PutMetricAlarm(env.ctx, &cloudwatch.PutMetricAlarmInput{
		AlarmName:          aws.String(alarmName),
		MetricName:         aws.String(metricName),
		Namespace:          aws.String(namespace),
		Statistic:          types.StatisticAverage,
		Period:             aws.Int32(60),
		EvaluationPeriods:  aws.Int32(2),
		DatapointsToAlarm:  aws.Int32(2),
		Threshold:          aws.Float64(80),
		ComparisonOperator: types.ComparisonOperatorGreaterThanThreshold,
		TreatMissingData:   aws.String("breaching"),
	}); err != nil {
		return fmt.Errorf("simulith put metric alarm: %w", err)
	}

	ts := time.Now().UTC()
	if _, err := env.sim.PutMetricData(env.ctx, &cloudwatch.PutMetricDataInput{
		Namespace: aws.String(namespace),
		MetricData: []types.MetricDatum{
			{
				MetricName: aws.String(metricName),
				Timestamp:  aws.Time(ts),
				Value:      aws.Float64(95),
				Unit:       types.StandardUnitCount,
			},
		},
	}); err != nil {
		return fmt.Errorf("simulith put metric data: %w", err)
	}

	simDesc, err := env.sim.DescribeAlarms(env.ctx, &cloudwatch.DescribeAlarmsInput{
		AlarmNames: []string{alarmName},
	})
	if err != nil {
		return fmt.Errorf("simulith describe alarms: %w", err)
	}
	for _, a := range simDesc.MetricAlarms {
		if aws.ToString(a.AlarmName) != alarmName {
			continue
		}
		if aws.ToInt32(a.DatapointsToAlarm) != 2 {
			return fmt.Errorf("simulith: expected DatapointsToAlarm=2, got %d", aws.ToInt32(a.DatapointsToAlarm))
		}
		if a.StateValue != types.StateValueAlarm {
			return fmt.Errorf("simulith: expected ALARM with TreatMissingData=breaching, got %s", a.StateValue)
		}
	}
	return nil
}

func scenarioDeleteAlarms(env *env) error {
	alarmName := env.alarmName("delete")
	namespace := env.namespace("delete")
	metricName := env.metricName("delete")
	defer env.cleanupAWSAlarm(alarmName)

	if _, err := env.sim.PutMetricAlarm(env.ctx, putAlarmInput(alarmName, namespace, metricName)); err != nil {
		return fmt.Errorf("simulith put metric alarm: %w", err)
	}

	if _, err := env.sim.DeleteAlarms(env.ctx, &cloudwatch.DeleteAlarmsInput{
		AlarmNames: []string{alarmName},
	}); err != nil {
		return fmt.Errorf("simulith delete alarms: %w", err)
	}
	if err := assertAlarmGoneSim(env, alarmName); err != nil {
		return err
	}

	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.PutMetricAlarm(env.ctx, putAlarmInput(alarmName, namespace, metricName)); err != nil {
		return fmt.Errorf("aws put metric alarm: %w", err)
	}
	env.registerAWSAlarm(alarmName)

	if _, err := env.aws.DeleteAlarms(env.ctx, &cloudwatch.DeleteAlarmsInput{
		AlarmNames: []string{alarmName},
	}); err != nil {
		return fmt.Errorf("aws delete alarms: %w", err)
	}
	env.unregisterAWSAlarm(alarmName)
	return assertAlarmGoneAWS(env, alarmName)
}

func alarmInList(alarms []types.MetricAlarm, name string) bool {
	for _, a := range alarms {
		if aws.ToString(a.AlarmName) == name {
			return true
		}
	}
	return false
}

func assertAlarmGoneSim(env *env, name string) error {
	out, err := env.sim.DescribeAlarms(env.ctx, &cloudwatch.DescribeAlarmsInput{
		AlarmNames: []string{name},
	})
	if err != nil {
		return fmt.Errorf("simulith describe alarms after delete: %w", err)
	}
	if alarmInList(out.MetricAlarms, name) {
		return fmt.Errorf("simulith: alarm %q still present after delete", name)
	}
	return nil
}

func assertAlarmGoneAWS(env *env, name string) error {
	out, err := env.aws.DescribeAlarms(env.ctx, &cloudwatch.DescribeAlarmsInput{
		AlarmNames: []string{name},
	})
	if err != nil {
		return fmt.Errorf("aws describe alarms after delete: %w", err)
	}
	if alarmInList(out.MetricAlarms, name) {
		return fmt.Errorf("aws: alarm %q still present after delete", name)
	}
	return nil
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
	ok, diff, detail := compare.EqualCloudWatchAlarmsWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
