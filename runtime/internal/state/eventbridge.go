package state

import (
	"context"
	"errors"
)

// ErrEventBridgeRuleNotFound indicates the rule does not exist.
var ErrEventBridgeRuleNotFound = errors.New("eventbridge rule not found")

// ErrEventBridgeBusNotFound indicates the event bus does not exist.
var ErrEventBridgeBusNotFound = errors.New("eventbridge bus not found")

// ErrEventBridgeBusExists indicates the event bus already exists.
var ErrEventBridgeBusExists = errors.New("eventbridge bus already exists")

// ErrEventBridgeArchiveNotFound indicates the archive does not exist.
var ErrEventBridgeArchiveNotFound = errors.New("eventbridge archive not found")

// ErrEventBridgeArchiveExists indicates the archive already exists.
var ErrEventBridgeArchiveExists = errors.New("eventbridge archive already exists")

// ErrEventBridgeReplayNotFound indicates the replay does not exist.
var ErrEventBridgeReplayNotFound = errors.New("eventbridge replay not found")

// ErrEventBridgeReplayExists indicates the replay already exists.
var ErrEventBridgeReplayExists = errors.New("eventbridge replay already exists")

// DefaultEventBridgeBusName is the built-in default event bus.
const DefaultEventBridgeBusName = "default"

// StoredEventBridgeBus is a custom or default event bus.
type StoredEventBridgeBus struct {
	Name      string
	ARN       string
	CreatedAt string
}

// StoredEventBridgeRule is a rule on the default bus (schedule and/or event pattern).
type StoredEventBridgeRule struct {
	Name               string
	ARN                string
	ScheduleExpression string
	EventPattern       string
	State              string // ENABLED | DISABLED
	Description        string
	EventBusName       string
	LastInvokedAt      string // RFC3339 or empty
	CreatedAt          string
}

// StoredEventBridgeTarget is a rule target (typically Lambda).
type StoredEventBridgeTarget struct {
	EventBusName string
	RuleName     string
	TargetID     string
	ARN          string
	InputJSON    string // optional constant Input
}

// StoredEventBridgeArchive is a local event archive on a bus.
type StoredEventBridgeArchive struct {
	Name           string
	ARN            string
	EventBusName   string
	EventSourceARN string
	EventPattern   string
	Description    string
	State          string // ENABLED | DISABLED
	RetentionDays  int64
	EventCount     int64
	SizeBytes      int64
	CreationTime   string // RFC3339
}

// StoredArchiveEvent is one captured PutEvents payload.
type StoredArchiveEvent struct {
	ArchiveName string
	EventID     string
	EventTime   string // RFC3339
	Source      string
	DetailType  string
	Detail      string
	PayloadJSON string
}

// StoredEventBridgeReplay tracks a replay job.
type StoredEventBridgeReplay struct {
	ReplayName     string
	ReplayARN      string
	ArchiveName    string
	ArchiveARN     string
	State          string // RUNNING | COMPLETED | FAILED | CANCELLED
	EventStartTime string
	EventEndTime   string
	DestinationBus string
	CreationTime   string
	ReplayStart    string
	ReplayEnd      string
}

// EventBridgeStore persists EventBridge buses, rules, and targets.
type EventBridgeStore interface {
	PutEventBus(ctx context.Context, bus StoredEventBridgeBus) error
	GetEventBus(ctx context.Context, name string) (*StoredEventBridgeBus, error)
	ListEventBuses(ctx context.Context) ([]StoredEventBridgeBus, error)
	DeleteEventBus(ctx context.Context, name string) (bool, error)
	EnsureDefaultEventBus(ctx context.Context, arn, createdAt string) error

	PutRule(ctx context.Context, rule StoredEventBridgeRule) error
	GetRule(ctx context.Context, bus, name string) (*StoredEventBridgeRule, error)
	ListRules(ctx context.Context, bus string) ([]StoredEventBridgeRule, error)
	DeleteRule(ctx context.Context, bus, name string) (bool, error)
	SetRuleState(ctx context.Context, bus, name, state string) error
	TouchRuleInvoked(ctx context.Context, bus, name, at string) error

	PutTargets(ctx context.Context, bus, ruleName string, targets []StoredEventBridgeTarget) error
	ListTargets(ctx context.Context, bus, ruleName string) ([]StoredEventBridgeTarget, error)
	RemoveTargets(ctx context.Context, bus, ruleName string, ids []string) error

	ClearEventBridge(ctx context.Context) error

	PutArchive(ctx context.Context, archive StoredEventBridgeArchive) error
	GetArchive(ctx context.Context, name string) (*StoredEventBridgeArchive, error)
	ListArchives(ctx context.Context, eventSourceARN, namePrefix string) ([]StoredEventBridgeArchive, error)
	UpdateArchive(ctx context.Context, archive StoredEventBridgeArchive) error
	DeleteArchive(ctx context.Context, name string) (bool, error)
	AppendArchiveEvent(ctx context.Context, ev StoredArchiveEvent) error
	ListArchiveEvents(ctx context.Context, archiveName, startTime, endTime string) ([]StoredArchiveEvent, error)
	PurgeArchiveEventsBefore(ctx context.Context, archiveName, beforeRFC3339 string) error

	PutReplay(ctx context.Context, replay StoredEventBridgeReplay) error
	GetReplay(ctx context.Context, name string) (*StoredEventBridgeReplay, error)
	ListReplays(ctx context.Context, eventSourceARN string) ([]StoredEventBridgeReplay, error)
	UpdateReplay(ctx context.Context, replay StoredEventBridgeReplay) error
}
