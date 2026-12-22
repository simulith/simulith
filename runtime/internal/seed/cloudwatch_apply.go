package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

func cloudWatchLogGroupARN(region, accountID, name string) string {
	return fmt.Sprintf("arn:aws:logs:%s:%s:log-group:%s", region, accountID, name)
}

func cloudWatchLogStreamARN(region, accountID, groupName, streamName string) string {
	return cloudWatchLogGroupARN(region, accountID, groupName) + ":log-stream:" + streamName
}

func applyCloudWatchLogs(ctx context.Context, store *state.SQLiteStore, fixture CloudWatchLogsFixture, opts ApplyOptions) error {
	if len(fixture.LogGroups) == 0 {
		return nil
	}

	region := opts.Region
	if region == "" {
		region = "us-east-1"
	}
	accountID := opts.AccountID
	if accountID == "" {
		accountID = defaultAccountID
	}

	for i, group := range fixture.LogGroups {
		if group.Name == "" {
			return fmt.Errorf("cloudwatchLogs.logGroups[%d].name is required", i)
		}
		if _, err := store.GetLogGroup(ctx, group.Name); err == nil {
			return fmt.Errorf("cloudwatchLogs.logGroups[%d] %q already exists", i, group.Name)
		} else if err != state.ErrCloudWatchLogGroupNotFound {
			return fmt.Errorf("cloudwatchLogs.logGroups[%d] %q: %w", i, group.Name, err)
		}

		createdAt := group.CreationTimeMs
		if createdAt == 0 {
			createdAt = time.Now().UTC().UnixMilli()
		}
		if err := store.PutLogGroup(ctx, state.StoredCloudWatchLogGroup{
			Name:         group.Name,
			ARN:          cloudWatchLogGroupARN(region, accountID, group.Name),
			CreationTime: createdAt,
		}); err != nil {
			return fmt.Errorf("cloudwatchLogs.logGroups[%d] %q: %w", i, group.Name, err)
		}

		for j, stream := range group.Streams {
			if stream.Name == "" {
				return fmt.Errorf("cloudwatchLogs.logGroups[%d].streams[%d].name is required", i, j)
			}
			if _, err := store.GetLogStream(ctx, group.Name, stream.Name); err == nil {
				return fmt.Errorf("cloudwatchLogs.logGroups[%d].streams[%d] %q already exists", i, j, stream.Name)
			} else if err != state.ErrCloudWatchLogStreamNotFound {
				return fmt.Errorf("cloudwatchLogs.logGroups[%d].streams[%d] %q: %w", i, j, stream.Name, err)
			}

			streamCreated := stream.CreationTimeMs
			if streamCreated == 0 {
				streamCreated = createdAt
			}
			if err := store.PutLogStream(ctx, state.StoredCloudWatchLogStream{
				LogGroupName: group.Name,
				Name:         stream.Name,
				ARN:          cloudWatchLogStreamARN(region, accountID, group.Name, stream.Name),
				CreationTime: streamCreated,
			}); err != nil {
				return fmt.Errorf("cloudwatchLogs.logGroups[%d].streams[%d] %q: %w", i, j, stream.Name, err)
			}

			if len(stream.Events) == 0 {
				continue
			}
			storedEvents := make([]state.StoredCloudWatchLogEvent, 0, len(stream.Events))
			for k, ev := range stream.Events {
				if ev.Message == "" {
					return fmt.Errorf("cloudwatchLogs.logGroups[%d].streams[%d].events[%d].message is required", i, j, k)
				}
				ts := ev.TimestampMs
				if ts == 0 {
					ts = streamCreated + int64(k+1)
				}
				ingest := ev.IngestionTimeMs
				if ingest == 0 {
					ingest = ts
				}
				storedEvents = append(storedEvents, state.StoredCloudWatchLogEvent{
					TimestampMs:   ts,
					Message:       ev.Message,
					IngestionTime: ingest,
				})
			}
			if _, err := store.AppendLogEvents(ctx, group.Name, stream.Name, storedEvents, ""); err != nil {
				return fmt.Errorf("cloudwatchLogs.logGroups[%d].streams[%d] events: %w", i, j, err)
			}
		}
	}

	return nil
}
