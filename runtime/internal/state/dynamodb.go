package state

import "context"

// StoredItem is a persisted DynamoDB item row.
type StoredItem struct {
	Key  string
	JSON []byte
}

// DynamoDBStore persists DynamoDB table metadata and items.
type DynamoDBStore interface {
	PutTable(ctx context.Context, name string, definitionJSON []byte) error
	GetTable(ctx context.Context, name string) ([]byte, error)
	UpdateTable(ctx context.Context, name string, definitionJSON []byte) error
	DeleteTable(ctx context.Context, tableName string) error
	ListTables(ctx context.Context, filter ListTablesFilter) (*ListTablesPage, error)
	PutItem(ctx context.Context, tableName, itemKey string, itemJSON []byte) error
	GetItem(ctx context.Context, tableName, itemKey string) ([]byte, error)
	DeleteItem(ctx context.Context, tableName, itemKey string) error
	ListItemsForTable(ctx context.Context, tableName string) ([]StoredItem, error)
	PutDynamoDBStream(ctx context.Context, stream StoredDynamoDBStream) error
	GetDynamoDBStream(ctx context.Context, streamArn string) (StoredDynamoDBStream, error)
	ListDynamoDBStreams(ctx context.Context, tableName, exclusiveStartArn string, limit int) ([]StoredDynamoDBStream, error)
	CloseDynamoDBStream(ctx context.Context, streamArn, endingSequence string) error
	DeleteDynamoDBStream(ctx context.Context, streamArn string) error
	DeleteDynamoDBStreamsForTable(ctx context.Context, tableName string) error
	AppendDynamoDBStreamRecord(ctx context.Context, streamArn string, record func(sequence string) ([]byte, error)) error
	ListDynamoDBStreamRecords(ctx context.Context, streamArn, afterSequence string, limit int) ([]StoredDynamoDBStreamRecord, error)
	ResetDynamoDB(ctx context.Context) error
	Close() error
}
