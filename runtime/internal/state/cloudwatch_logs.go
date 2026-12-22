package state

import (
	"context"
	"errors"
)

// ErrCloudWatchLogGroupNotFound indicates the log group does not exist.
var ErrCloudWatchLogGroupNotFound = errors.New("cloudwatch log group not found")

// ErrCloudWatchLogGroupExists indicates the log group already exists.
var ErrCloudWatchLogGroupExists = errors.New("cloudwatch log group already exists")

// ErrCloudWatchLogStreamNotFound indicates the log stream does not exist.
var ErrCloudWatchLogStreamNotFound = errors.New("cloudwatch log stream not found")

// ErrCloudWatchLogStreamExists indicates the log stream already exists.
var ErrCloudWatchLogStreamExists = errors.New("cloudwatch log stream already exists")

// ErrCloudWatchInvalidSequenceToken indicates PutLogEvents sequence token mismatch.
var ErrCloudWatchInvalidSequenceToken = errors.New("cloudwatch invalid sequence token")

// StoredCloudWatchLogGroup is a CloudWatch Logs log group.
type StoredCloudWatchLogGroup struct {
	Name            string
	ARN             string
	RetentionInDays *int
	CreationTime    int64 // epoch ms
}

// StoredCloudWatchLogStream is a log stream within a group.
type StoredCloudWatchLogStream struct {
	LogGroupName        string
	Name                string
	ARN                 string
	CreationTime        int64
	FirstEventTimestamp int64
	LastEventTimestamp  int64
	LastIngestionTime   int64
	UploadSequenceToken string
}

// StoredCloudWatchLogEvent is a single log event.
type StoredCloudWatchLogEvent struct {
	TimestampMs   int64
	Message       string
	IngestionTime int64
}

// CloudWatchGetLogEventsParams filters GetLogEvents reads.
type CloudWatchGetLogEventsParams struct {
	Limit         int
	StartTime     int64 // epoch ms; 0 = no lower bound
	EndTime       int64 // epoch ms; 0 = no upper bound
	StartFromHead bool
}

// CloudWatchFilterLogEventsParams filters FilterLogEvents reads across streams.
type CloudWatchFilterLogEventsParams struct {
	Limit               int
	StartTime           int64 // epoch ms; 0 = no lower bound
	EndTime             int64 // epoch ms; 0 = no upper bound
	FilterPattern       string
	LogStreamNames      []string
	LogStreamNamePrefix string
}

// StoredCloudWatchFilteredLogEvent is a log event returned by FilterLogEvents.
type StoredCloudWatchFilteredLogEvent struct {
	LogStreamName string
	TimestampMs   int64
	Message       string
	IngestionTime int64
}

// CloudWatchLogsStore persists CloudWatch Logs groups, streams, and events.
type CloudWatchLogsStore interface {
	PutLogGroup(ctx context.Context, group StoredCloudWatchLogGroup) error
	GetLogGroup(ctx context.Context, name string) (*StoredCloudWatchLogGroup, error)
	ListLogGroups(ctx context.Context, prefix string, limit int) ([]StoredCloudWatchLogGroup, error)
	DeleteLogGroup(ctx context.Context, name string) (bool, error)

	PutLogStream(ctx context.Context, stream StoredCloudWatchLogStream) error
	GetLogStream(ctx context.Context, groupName, streamName string) (*StoredCloudWatchLogStream, error)
	ListLogStreams(ctx context.Context, groupName, prefix string, limit int) ([]StoredCloudWatchLogStream, error)
	DeleteLogStream(ctx context.Context, groupName, streamName string) (bool, error)
	DeleteLogStreamsByGroup(ctx context.Context, groupName string) error

	AppendLogEvents(ctx context.Context, groupName, streamName string, events []StoredCloudWatchLogEvent, expectedToken string) (nextToken string, err error)
	ListLogEvents(ctx context.Context, groupName, streamName string, limit int) ([]StoredCloudWatchLogEvent, error)
	GetLogEvents(ctx context.Context, groupName, streamName string, params CloudWatchGetLogEventsParams) ([]StoredCloudWatchLogEvent, error)
	FilterLogEvents(ctx context.Context, groupName string, params CloudWatchFilterLogEventsParams) ([]StoredCloudWatchFilteredLogEvent, error)

	ClearCloudWatchLogs(ctx context.Context) error
}
