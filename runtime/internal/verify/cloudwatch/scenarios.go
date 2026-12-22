package cloudwatch

import (
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "log-group-lifecycle", run: scenarioLogGroupLifecycle},
	{name: "put-log-events", run: scenarioPutLogEvents},
	{name: "get-log-events", run: scenarioGetLogEvents},
	{name: "filter-log-events", run: scenarioFilterLogEvents},
	{name: "logs-insights", run: scenarioLogsInsights},
	{name: "logs-insights-depth", run: scenarioLogsInsightsDepth},
	{name: "logs-insights-parse", run: scenarioLogsInsightsParse},
	{name: "logs-insights-bin", run: scenarioLogsInsightsBin},
	{name: "logs-insights-pipeline", run: scenarioLogsInsightsPipeline},
}

func scenarioLogGroupLifecycle(env *env) error {
	group := env.logGroupName("life")
	defer env.cleanupAWSLogGroup(group)

	if _, err := env.sim.CreateLogGroup(env.ctx, &cloudwatchlogs.CreateLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith create log group: %w", err)
	}

	simDesc, err := env.sim.DescribeLogGroups(env.ctx, &cloudwatchlogs.DescribeLogGroupsInput{
		LogGroupNamePrefix: aws.String(group),
	})
	if err != nil {
		return fmt.Errorf("simulith describe log groups: %w", err)
	}
	if !logGroupInList(simDesc.LogGroups, group) {
		return fmt.Errorf("simulith: log group %q not in DescribeLogGroups", group)
	}
	simDescSnapshot := simDesc

	if _, err := env.sim.DeleteLogGroup(env.ctx, &cloudwatchlogs.DeleteLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith delete log group: %w", err)
	}
	if err := assertLogGroupGoneSim(env, group); err != nil {
		return err
	}

	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.CreateLogGroup(env.ctx, &cloudwatchlogs.CreateLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("aws create log group: %w", err)
	}
	env.registerAWSLogGroup(group)

	awsDesc, err := env.aws.DescribeLogGroups(env.ctx, &cloudwatchlogs.DescribeLogGroupsInput{
		LogGroupNamePrefix: aws.String(group),
	})
	if err != nil {
		return fmt.Errorf("aws describe log groups: %w", err)
	}
	if err := compareOutputs(awsDesc, simDescSnapshot); err != nil {
		return err
	}

	if _, err := env.aws.DeleteLogGroup(env.ctx, &cloudwatchlogs.DeleteLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("aws delete log group: %w", err)
	}
	env.untrackAWSLogGroup(group)
	return assertLogGroupGoneAWS(env, group)
}

func scenarioPutLogEvents(env *env) error {
	group := env.logGroupName("events")
	stream := "verify-stream"
	defer env.cleanupAWSLogGroup(group)

	if _, err := env.sim.CreateLogGroup(env.ctx, &cloudwatchlogs.CreateLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith create log group: %w", err)
	}
	if _, err := env.sim.CreateLogStream(env.ctx, &cloudwatchlogs.CreateLogStreamInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
	}); err != nil {
		return fmt.Errorf("simulith create log stream: %w", err)
	}

	ts := time.Now().UnixMilli()
	msg := "simulith verify cloudwatch"
	if _, err := env.sim.PutLogEvents(env.ctx, &cloudwatchlogs.PutLogEventsInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
		LogEvents: []types.InputLogEvent{
			{Timestamp: aws.Int64(ts), Message: aws.String(msg)},
		},
	}); err != nil {
		return fmt.Errorf("simulith put log events: %w", err)
	}

	simStreams, err := env.sim.DescribeLogStreams(env.ctx, &cloudwatchlogs.DescribeLogStreamsInput{
		LogGroupName: aws.String(group),
	})
	if err != nil {
		return fmt.Errorf("simulith describe log streams: %w", err)
	}
	if !logStreamInList(simStreams.LogStreams, stream) {
		return fmt.Errorf("simulith: stream %q not found", stream)
	}
	simStreamsSnapshot := simStreams

	if _, err := env.sim.DeleteLogGroup(env.ctx, &cloudwatchlogs.DeleteLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith delete log group: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.CreateLogGroup(env.ctx, &cloudwatchlogs.CreateLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("aws create log group: %w", err)
	}
	env.registerAWSLogGroup(group)

	if _, err := env.aws.CreateLogStream(env.ctx, &cloudwatchlogs.CreateLogStreamInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
	}); err != nil {
		return fmt.Errorf("aws create log stream: %w", err)
	}

	if _, err := env.aws.PutLogEvents(env.ctx, &cloudwatchlogs.PutLogEventsInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
		LogEvents: []types.InputLogEvent{
			{Timestamp: aws.Int64(ts), Message: aws.String(msg)},
		},
	}); err != nil {
		return fmt.Errorf("aws put log events: %w", err)
	}

	awsStreams, err := env.aws.DescribeLogStreams(env.ctx, &cloudwatchlogs.DescribeLogStreamsInput{
		LogGroupName: aws.String(group),
	})
	if err != nil {
		return fmt.Errorf("aws describe log streams: %w", err)
	}
	if err := compareOutputs(awsStreams, simStreamsSnapshot); err != nil {
		return err
	}

	if _, err := env.aws.DeleteLogGroup(env.ctx, &cloudwatchlogs.DeleteLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("aws delete log group: %w", err)
	}
	env.untrackAWSLogGroup(group)
	return nil
}

func scenarioGetLogEvents(env *env) error {
	group := env.logGroupName("get")
	stream := "verify-stream"
	defer env.cleanupAWSLogGroup(group)

	if _, err := env.sim.CreateLogGroup(env.ctx, &cloudwatchlogs.CreateLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith create log group: %w", err)
	}
	if _, err := env.sim.CreateLogStream(env.ctx, &cloudwatchlogs.CreateLogStreamInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
	}); err != nil {
		return fmt.Errorf("simulith create log stream: %w", err)
	}

	ts1 := time.Now().UnixMilli()
	ts2 := ts1 + 1
	msg1 := "simulith verify get-log-events one"
	msg2 := "simulith verify get-log-events two"
	if _, err := env.sim.PutLogEvents(env.ctx, &cloudwatchlogs.PutLogEventsInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
		LogEvents: []types.InputLogEvent{
			{Timestamp: aws.Int64(ts1), Message: aws.String(msg1)},
			{Timestamp: aws.Int64(ts2), Message: aws.String(msg2)},
		},
	}); err != nil {
		return fmt.Errorf("simulith put log events: %w", err)
	}

	simEvents, err := env.sim.GetLogEvents(env.ctx, &cloudwatchlogs.GetLogEventsInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
		StartFromHead: aws.Bool(true),
		Limit:         aws.Int32(10),
	})
	if err != nil {
		return fmt.Errorf("simulith get log events: %w", err)
	}
	if len(simEvents.Events) != 2 {
		return fmt.Errorf("simulith: expected 2 events, got %d", len(simEvents.Events))
	}
	simEventsSnapshot := simEvents

	if _, err := env.sim.DeleteLogGroup(env.ctx, &cloudwatchlogs.DeleteLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith delete log group: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.CreateLogGroup(env.ctx, &cloudwatchlogs.CreateLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("aws create log group: %w", err)
	}
	env.registerAWSLogGroup(group)

	if _, err := env.aws.CreateLogStream(env.ctx, &cloudwatchlogs.CreateLogStreamInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
	}); err != nil {
		return fmt.Errorf("aws create log stream: %w", err)
	}

	if _, err := env.aws.PutLogEvents(env.ctx, &cloudwatchlogs.PutLogEventsInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
		LogEvents: []types.InputLogEvent{
			{Timestamp: aws.Int64(ts1), Message: aws.String(msg1)},
			{Timestamp: aws.Int64(ts2), Message: aws.String(msg2)},
		},
	}); err != nil {
		return fmt.Errorf("aws put log events: %w", err)
	}

	awsEvents, err := waitGetLogEvents(env, &cloudwatchlogs.GetLogEventsInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
		StartFromHead: aws.Bool(true),
		Limit:         aws.Int32(10),
	}, 2)
	if err != nil {
		return fmt.Errorf("aws get log events: %w", err)
	}
	if err := compareOutputs(awsEvents, simEventsSnapshot); err != nil {
		return err
	}

	if _, err := env.aws.DeleteLogGroup(env.ctx, &cloudwatchlogs.DeleteLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("aws delete log group: %w", err)
	}
	env.untrackAWSLogGroup(group)
	return nil
}

func scenarioFilterLogEvents(env *env) error {
	group := env.logGroupName("filter")
	stream := "verify-stream"
	defer env.cleanupAWSLogGroup(group)

	if _, err := env.sim.CreateLogGroup(env.ctx, &cloudwatchlogs.CreateLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith create log group: %w", err)
	}
	if _, err := env.sim.CreateLogStream(env.ctx, &cloudwatchlogs.CreateLogStreamInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
	}); err != nil {
		return fmt.Errorf("simulith create log stream: %w", err)
	}

	ts1 := time.Now().UnixMilli()
	ts2 := ts1 + 1
	matchMsg := "simulith verify filter-log-events match"
	otherMsg := "simulith verify filter-log-events noise"
	if _, err := env.sim.PutLogEvents(env.ctx, &cloudwatchlogs.PutLogEventsInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
		LogEvents: []types.InputLogEvent{
			{Timestamp: aws.Int64(ts1), Message: aws.String(otherMsg)},
			{Timestamp: aws.Int64(ts2), Message: aws.String(matchMsg)},
		},
	}); err != nil {
		return fmt.Errorf("simulith put log events: %w", err)
	}

	simFiltered, err := env.sim.FilterLogEvents(env.ctx, &cloudwatchlogs.FilterLogEventsInput{
		LogGroupName:  aws.String(group),
		FilterPattern: aws.String("match"),
		Limit:         aws.Int32(10),
	})
	if err != nil {
		return fmt.Errorf("simulith filter log events: %w", err)
	}
	if len(simFiltered.Events) != 1 || aws.ToString(simFiltered.Events[0].Message) != matchMsg {
		return fmt.Errorf("simulith: expected one filtered event %q, got %+v", matchMsg, simFiltered.Events)
	}
	simFilteredSnapshot := simFiltered

	if _, err := env.sim.DeleteLogGroup(env.ctx, &cloudwatchlogs.DeleteLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith delete log group: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.CreateLogGroup(env.ctx, &cloudwatchlogs.CreateLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("aws create log group: %w", err)
	}
	env.registerAWSLogGroup(group)

	if _, err := env.aws.CreateLogStream(env.ctx, &cloudwatchlogs.CreateLogStreamInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
	}); err != nil {
		return fmt.Errorf("aws create log stream: %w", err)
	}

	if _, err := env.aws.PutLogEvents(env.ctx, &cloudwatchlogs.PutLogEventsInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
		LogEvents: []types.InputLogEvent{
			{Timestamp: aws.Int64(ts1), Message: aws.String(otherMsg)},
			{Timestamp: aws.Int64(ts2), Message: aws.String(matchMsg)},
		},
	}); err != nil {
		return fmt.Errorf("aws put log events: %w", err)
	}

	awsFiltered, err := waitFilterLogEvents(env, &cloudwatchlogs.FilterLogEventsInput{
		LogGroupName:  aws.String(group),
		FilterPattern: aws.String("match"),
		Limit:         aws.Int32(10),
	}, 1)
	if err != nil {
		return fmt.Errorf("aws filter log events: %w", err)
	}
	if err := compareOutputs(awsFiltered, simFilteredSnapshot); err != nil {
		return err
	}

	if _, err := env.aws.DeleteLogGroup(env.ctx, &cloudwatchlogs.DeleteLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("aws delete log group: %w", err)
	}
	env.untrackAWSLogGroup(group)
	return nil
}

func waitGetLogEvents(env *env, in *cloudwatchlogs.GetLogEventsInput, min int) (*cloudwatchlogs.GetLogEventsOutput, error) {
	deadline := time.Now().Add(30 * time.Second)
	var last *cloudwatchlogs.GetLogEventsOutput
	for {
		out, err := env.aws.GetLogEvents(env.ctx, in)
		if err != nil {
			return nil, err
		}
		last = out
		if len(out.Events) >= min {
			return out, nil
		}
		if time.Now().After(deadline) {
			return last, nil
		}
		select {
		case <-env.ctx.Done():
			return nil, env.ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func waitFilterLogEvents(env *env, in *cloudwatchlogs.FilterLogEventsInput, min int) (*cloudwatchlogs.FilterLogEventsOutput, error) {
	deadline := time.Now().Add(30 * time.Second)
	var last *cloudwatchlogs.FilterLogEventsOutput
	for {
		out, err := env.aws.FilterLogEvents(env.ctx, in)
		if err != nil {
			return nil, err
		}
		last = out
		if len(out.Events) >= min {
			return out, nil
		}
		if time.Now().After(deadline) {
			return last, nil
		}
		select {
		case <-env.ctx.Done():
			return nil, env.ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func logGroupInList(groups []types.LogGroup, name string) bool {
	for _, g := range groups {
		if aws.ToString(g.LogGroupName) == name {
			return true
		}
	}
	return false
}

func logStreamInList(streams []types.LogStream, name string) bool {
	for _, s := range streams {
		if aws.ToString(s.LogStreamName) == name {
			return true
		}
	}
	return false
}

func assertLogGroupGoneSim(env *env, name string) error {
	out, err := env.sim.DescribeLogGroups(env.ctx, &cloudwatchlogs.DescribeLogGroupsInput{
		LogGroupNamePrefix: aws.String(name),
	})
	if err != nil {
		return fmt.Errorf("simulith describe after delete: %w", err)
	}
	if logGroupInList(out.LogGroups, name) {
		return fmt.Errorf("simulith: log group still present after delete")
	}
	return nil
}

func assertLogGroupGoneAWS(env *env, name string) error {
	out, err := env.aws.DescribeLogGroups(env.ctx, &cloudwatchlogs.DescribeLogGroupsInput{
		LogGroupNamePrefix: aws.String(name),
	})
	if err != nil {
		return fmt.Errorf("aws describe after delete: %w", err)
	}
	if logGroupInList(out.LogGroups, name) {
		return fmt.Errorf("aws: log group still present after delete")
	}
	return nil
}

func (env *env) cleanupAWSLogGroup(name string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil || name == "" {
		return
	}
	_, err := env.aws.DeleteLogGroup(env.ctx, &cloudwatchlogs.DeleteLogGroupInput{
		LogGroupName: aws.String(name),
	})
	if err != nil {
		var notFound *types.ResourceNotFoundException
		if errors.As(err, &notFound) {
			env.untrackAWSLogGroup(name)
			return
		}
		fmt.Fprintf(env.output, "  warn: could not delete AWS log group %q: %v\n", name, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, name)
		}
		return
	}
	env.untrackAWSLogGroup(name)
}

func scenarioLogsInsights(env *env) error {
	group := env.logGroupName("insights")
	stream := "verify-stream"
	defer env.cleanupAWSLogGroup(group)

	if _, err := env.sim.CreateLogGroup(env.ctx, &cloudwatchlogs.CreateLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith create log group: %w", err)
	}
	if _, err := env.sim.CreateLogStream(env.ctx, &cloudwatchlogs.CreateLogStreamInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
	}); err != nil {
		return fmt.Errorf("simulith create log stream: %w", err)
	}

	ts := time.Now().Unix()
	matchMsg := "simulith verify logs-insights error marker"
	if _, err := env.sim.PutLogEvents(env.ctx, &cloudwatchlogs.PutLogEventsInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
		LogEvents: []types.InputLogEvent{
			{Timestamp: aws.Int64(ts * 1000), Message: aws.String("noise")},
			{Timestamp: aws.Int64(ts*1000 + 1), Message: aws.String(matchMsg)},
		},
	}); err != nil {
		return fmt.Errorf("simulith put log events: %w", err)
	}

	query := "fields @timestamp, @message | filter @message like /error marker/ | limit 5"
	startOut, err := env.sim.StartQuery(env.ctx, &cloudwatchlogs.StartQueryInput{
		LogGroupName: aws.String(group),
		StartTime:    aws.Int64(ts - 60),
		EndTime:      aws.Int64(ts + 60),
		QueryString:  aws.String(query),
	})
	if err != nil {
		return fmt.Errorf("simulith start query: %w", err)
	}
	queryID := aws.ToString(startOut.QueryId)
	if queryID == "" {
		return fmt.Errorf("simulith: empty query id")
	}

	results, err := waitInsightsQueryResults(env, queryID)
	if err != nil {
		return err
	}
	if len(results.Results) != 1 {
		return fmt.Errorf("simulith: expected 1 insight row, got %d", len(results.Results))
	}

	if _, err := env.sim.DeleteLogGroup(env.ctx, &cloudwatchlogs.DeleteLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith delete log group: %w", err)
	}
	return nil
}

func scenarioLogsInsightsDepth(env *env) error {
	group := env.logGroupName("insights-depth")
	streamA := "stream-a"
	streamB := "stream-b"
	defer env.cleanupAWSLogGroup(group)

	if _, err := env.sim.CreateLogGroup(env.ctx, &cloudwatchlogs.CreateLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith create log group: %w", err)
	}
	for _, stream := range []string{streamA, streamB} {
		if _, err := env.sim.CreateLogStream(env.ctx, &cloudwatchlogs.CreateLogStreamInput{
			LogGroupName:  aws.String(group),
			LogStreamName: aws.String(stream),
		}); err != nil {
			return fmt.Errorf("simulith create log stream: %w", err)
		}
	}

	ts := time.Now().Unix()
	if _, err := env.sim.PutLogEvents(env.ctx, &cloudwatchlogs.PutLogEventsInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(streamA),
		LogEvents: []types.InputLogEvent{
			{Timestamp: aws.Int64(ts * 1000), Message: aws.String("alpha one")},
			{Timestamp: aws.Int64(ts*1000 + 1), Message: aws.String("alpha two")},
		},
	}); err != nil {
		return fmt.Errorf("simulith put log events stream-a: %w", err)
	}
	if _, err := env.sim.PutLogEvents(env.ctx, &cloudwatchlogs.PutLogEventsInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(streamB),
		LogEvents: []types.InputLogEvent{
			{Timestamp: aws.Int64(ts * 1000), Message: aws.String("beta one")},
		},
	}); err != nil {
		return fmt.Errorf("simulith put log events stream-b: %w", err)
	}

	query := "stats count() by @logStream | limit 10"
	startOut, err := env.sim.StartQuery(env.ctx, &cloudwatchlogs.StartQueryInput{
		LogGroupName: aws.String(group),
		StartTime:    aws.Int64(ts - 60),
		EndTime:      aws.Int64(ts + 60),
		QueryString:  aws.String(query),
	})
	if err != nil {
		return fmt.Errorf("simulith start query: %w", err)
	}
	queryID := aws.ToString(startOut.QueryId)
	if queryID == "" {
		return fmt.Errorf("simulith: empty query id")
	}

	results, err := waitInsightsQueryResults(env, queryID)
	if err != nil {
		return err
	}
	if len(results.Results) != 2 {
		return fmt.Errorf("simulith: expected 2 stats rows, got %d", len(results.Results))
	}

	if _, err := env.sim.DeleteLogGroup(env.ctx, &cloudwatchlogs.DeleteLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith delete log group: %w", err)
	}
	return nil
}

func scenarioLogsInsightsParse(env *env) error {
	group := env.logGroupName("insights-parse")
	stream := "verify-stream"
	defer env.cleanupAWSLogGroup(group)

	if _, err := env.sim.CreateLogGroup(env.ctx, &cloudwatchlogs.CreateLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith create log group: %w", err)
	}
	if _, err := env.sim.CreateLogStream(env.ctx, &cloudwatchlogs.CreateLogStreamInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
	}); err != nil {
		return fmt.Errorf("simulith create log stream: %w", err)
	}

	ts := time.Now().Unix()
	if _, err := env.sim.PutLogEvents(env.ctx, &cloudwatchlogs.PutLogEventsInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
		LogEvents: []types.InputLogEvent{
			{Timestamp: aws.Int64(ts * 1000), Message: aws.String("level=INFO boot")},
			{Timestamp: aws.Int64(ts*1000 + 1), Message: aws.String("level=ERROR fail")},
		},
	}); err != nil {
		return fmt.Errorf("simulith put log events: %w", err)
	}

	query := "fields @message, level | parse @message /level=(?<level>\\w+)/ | limit 10"
	startOut, err := env.sim.StartQuery(env.ctx, &cloudwatchlogs.StartQueryInput{
		LogGroupName: aws.String(group),
		StartTime:    aws.Int64(ts - 60),
		EndTime:      aws.Int64(ts + 60),
		QueryString:  aws.String(query),
	})
	if err != nil {
		return fmt.Errorf("simulith start query: %w", err)
	}
	queryID := aws.ToString(startOut.QueryId)
	if queryID == "" {
		return fmt.Errorf("simulith: empty query id")
	}

	results, err := waitInsightsQueryResults(env, queryID)
	if err != nil {
		return err
	}
	if len(results.Results) != 2 {
		return fmt.Errorf("simulith: expected 2 parse rows, got %d", len(results.Results))
	}

	if _, err := env.sim.DeleteLogGroup(env.ctx, &cloudwatchlogs.DeleteLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith delete log group: %w", err)
	}
	return nil
}

func scenarioLogsInsightsBin(env *env) error {
	group := env.logGroupName("insights-bin")
	stream := "stream-a"
	defer env.cleanupAWSLogGroup(group)

	if _, err := env.sim.CreateLogGroup(env.ctx, &cloudwatchlogs.CreateLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith create log group: %w", err)
	}
	if _, err := env.sim.CreateLogStream(env.ctx, &cloudwatchlogs.CreateLogStreamInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
	}); err != nil {
		return fmt.Errorf("simulith create log stream: %w", err)
	}

	base := time.Date(2026, 9, 22, 12, 0, 0, 0, time.UTC)
	if _, err := env.sim.PutLogEvents(env.ctx, &cloudwatchlogs.PutLogEventsInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
		LogEvents: []types.InputLogEvent{
			{Timestamp: aws.Int64(base.UnixMilli()), Message: aws.String("one")},
			{Timestamp: aws.Int64(base.Add(3 * time.Minute).UnixMilli()), Message: aws.String("two")},
		},
	}); err != nil {
		return fmt.Errorf("simulith put log events: %w", err)
	}

	query := "stats count() by bin(@timestamp, 2m) | limit 10"
	startOut, err := env.sim.StartQuery(env.ctx, &cloudwatchlogs.StartQueryInput{
		LogGroupName: aws.String(group),
		StartTime:    aws.Int64(base.Unix() - 60),
		EndTime:      aws.Int64(base.Add(10 * time.Minute).Unix()),
		QueryString:  aws.String(query),
	})
	if err != nil {
		return fmt.Errorf("simulith start query: %w", err)
	}
	queryID := aws.ToString(startOut.QueryId)
	if queryID == "" {
		return fmt.Errorf("simulith: empty query id")
	}

	results, err := waitInsightsQueryResults(env, queryID)
	if err != nil {
		return err
	}
	if len(results.Results) != 2 {
		return fmt.Errorf("simulith: expected 2 bin rows, got %d", len(results.Results))
	}

	if _, err := env.sim.DeleteLogGroup(env.ctx, &cloudwatchlogs.DeleteLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith delete log group: %w", err)
	}
	return nil
}

func waitInsightsQueryResults(env *env, queryID string) (*cloudwatchlogs.GetQueryResultsOutput, error) {
	deadline := time.Now().Add(5 * time.Second)
	for {
		results, err := env.sim.GetQueryResults(env.ctx, &cloudwatchlogs.GetQueryResultsInput{
			QueryId: aws.String(queryID),
		})
		if err != nil {
			return nil, fmt.Errorf("simulith get query results: %w", err)
		}
		switch results.Status {
		case types.QueryStatusComplete:
			return results, nil
		case types.QueryStatusRunning:
			if time.Now().After(deadline) {
				return nil, fmt.Errorf("simulith: query still running after timeout")
			}
			time.Sleep(10 * time.Millisecond)
		default:
			return nil, fmt.Errorf("simulith: unexpected query status %s", results.Status)
		}
	}
}

func scenarioLogsInsightsPipeline(env *env) error {
	group := env.logGroupName("insights-pipeline")
	stream := "stream-a"
	defer env.cleanupAWSLogGroup(group)

	if _, err := env.sim.CreateLogGroup(env.ctx, &cloudwatchlogs.CreateLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith create log group: %w", err)
	}
	if _, err := env.sim.CreateLogStream(env.ctx, &cloudwatchlogs.CreateLogStreamInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
	}); err != nil {
		return fmt.Errorf("simulith create log stream: %w", err)
	}

	ts := time.Now().Unix()
	if _, err := env.sim.PutLogEvents(env.ctx, &cloudwatchlogs.PutLogEventsInput{
		LogGroupName:  aws.String(group),
		LogStreamName: aws.String(stream),
		LogEvents: []types.InputLogEvent{
			{Timestamp: aws.Int64(ts * 1000), Message: aws.String("level=INFO ok")},
			{Timestamp: aws.Int64(ts*1000 + 1), Message: aws.String("level=ERROR fail")},
		},
	}); err != nil {
		return fmt.Errorf("simulith put log events: %w", err)
	}

	query := "parse @message /level=(?<level>\\w+)/ | filter level = 'ERROR' | fields @message, level | limit 10"
	startOut, err := env.sim.StartQuery(env.ctx, &cloudwatchlogs.StartQueryInput{
		LogGroupName: aws.String(group),
		StartTime:    aws.Int64(ts - 60),
		EndTime:      aws.Int64(ts + 60),
		QueryString:  aws.String(query),
	})
	if err != nil {
		return fmt.Errorf("simulith start query: %w", err)
	}
	queryID := aws.ToString(startOut.QueryId)
	if queryID == "" {
		return fmt.Errorf("simulith: empty query id")
	}

	results, err := waitInsightsQueryResults(env, queryID)
	if err != nil {
		return err
	}
	if len(results.Results) != 1 {
		return fmt.Errorf("simulith: expected 1 pipeline row, got %d", len(results.Results))
	}

	if _, err := env.sim.DeleteLogGroup(env.ctx, &cloudwatchlogs.DeleteLogGroupInput{
		LogGroupName: aws.String(group),
	}); err != nil {
		return fmt.Errorf("simulith delete log group: %w", err)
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
	ok, diff, detail := compare.EqualCloudWatchLogsWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
