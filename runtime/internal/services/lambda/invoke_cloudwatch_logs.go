package lambda

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

func cloudWatchLogsFromStore(s state.LambdaStore) state.CloudWatchLogsStore {
	ls, _ := s.(state.CloudWatchLogsStore)
	return ls
}

func lambdaLogGroupName(functionName string) string {
	return "/aws/lambda/" + functionName
}

func lambdaLogStreamName(now time.Time) string {
	return now.UTC().Format("2006/01/02/") + "[$LATEST]simulith"
}

func (h *Handler) publishInvokeLogs(ctx context.Context, fn state.LambdaFunction, outcome *invokeOutcome, duration time.Duration, requestID string) {
	if h.Logs == nil || outcome == nil || requestID == "" {
		return
	}
	now := time.Now().UTC()
	groupName := lambdaLogGroupName(fn.FunctionName)
	streamName := lambdaLogStreamName(now)

	if err := h.ensureLambdaLogGroup(ctx, groupName, now); err != nil {
		if h.Logger != nil {
			h.Logger.Warn("lambda invoke: cloudwatch log group", "group", groupName, "error", err)
		}
		return
	}
	if err := h.ensureLambdaLogStream(ctx, groupName, streamName, now); err != nil {
		if h.Logger != nil {
			h.Logger.Warn("lambda invoke: cloudwatch log stream", "stream", streamName, "error", err)
		}
		return
	}

	ms := now.UnixMilli()
	ingest := ms
	lines := []string{
		fmt.Sprintf("START RequestId: %s Version: $LATEST", requestID),
	}
	if len(outcome.logs) > 0 {
		for _, line := range strings.Split(strings.TrimSuffix(string(outcome.logs), "\n"), "\n") {
			if line != "" {
				lines = append(lines, line)
			}
		}
	}
	memMB := fn.MemorySize
	if memMB <= 0 {
		memMB = 128
	}
	lines = append(lines,
		fmt.Sprintf("END RequestId: %s", requestID),
		fmt.Sprintf("REPORT RequestId: %s\tDuration: %.2f ms\tBilled Duration: %d ms\tMemory Size: %d MB\tMax Memory Used: %d MB",
			requestID, float64(duration.Microseconds())/1000.0, duration.Milliseconds(), memMB, memMB),
	)

	events := make([]state.StoredCloudWatchLogEvent, 0, len(lines))
	for i, msg := range lines {
		ts := ms + int64(i)
		events = append(events, state.StoredCloudWatchLogEvent{
			TimestampMs:   ts,
			Message:       msg,
			IngestionTime: ingest,
		})
	}

	stream, err := h.Logs.GetLogStream(ctx, groupName, streamName)
	if err != nil {
		if h.Logger != nil {
			h.Logger.Warn("lambda invoke: get log stream", "error", err)
		}
		return
	}
	token := stream.UploadSequenceToken
	if _, err := h.Logs.AppendLogEvents(ctx, groupName, streamName, events, token); err != nil {
		if h.Logger != nil {
			h.Logger.Warn("lambda invoke: append log events", "error", err)
		}
	}
}

func (h *Handler) ensureLambdaLogGroup(ctx context.Context, name string, now time.Time) error {
	if _, err := h.Logs.GetLogGroup(ctx, name); err == nil {
		return nil
	} else if !errors.Is(err, state.ErrCloudWatchLogGroupNotFound) {
		return err
	}
	region := h.Region
	if region == "" {
		region = defaultRegion
	}
	accountID := h.AccountID
	if accountID == "" {
		accountID = defaultAccountID
	}
	arn := fmt.Sprintf("arn:aws:logs:%s:%s:log-group:%s:*", region, accountID, name)
	err := h.Logs.PutLogGroup(ctx, state.StoredCloudWatchLogGroup{
		Name:         name,
		ARN:          arn,
		CreationTime: now.UnixMilli(),
	})
	if errors.Is(err, state.ErrCloudWatchLogGroupExists) {
		return nil
	}
	return err
}

func (h *Handler) ensureLambdaLogStream(ctx context.Context, groupName, streamName string, now time.Time) error {
	if _, err := h.Logs.GetLogStream(ctx, groupName, streamName); err == nil {
		return nil
	} else if !errors.Is(err, state.ErrCloudWatchLogStreamNotFound) {
		return err
	}
	region := h.Region
	if region == "" {
		region = defaultRegion
	}
	accountID := h.AccountID
	if accountID == "" {
		accountID = defaultAccountID
	}
	streamARN := fmt.Sprintf("arn:aws:logs:%s:%s:log-group:%s:log-stream:%s", region, accountID, groupName, streamName)
	err := h.Logs.PutLogStream(ctx, state.StoredCloudWatchLogStream{
		LogGroupName: groupName,
		Name:         streamName,
		ARN:          streamARN,
		CreationTime: now.UnixMilli(),
	})
	if errors.Is(err, state.ErrCloudWatchLogStreamExists) {
		return nil
	}
	return err
}
