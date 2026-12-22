package state

import "context"

// StoredParameter is a persisted SSM parameter row.
type StoredParameter struct {
	Name         string
	Type         string // String, StringList, SecureString
	Value        string
	Version      int
	LastModified string
	DataType     string
	Tier         string // Standard (Advanced deferred)
	TagsJSON     []byte // JSON object
}

// SSMStore persists Parameter Store data in SQLite.
type SSMStore interface {
	PutParameter(ctx context.Context, param StoredParameter) error
	PutStoredParameter(ctx context.Context, param StoredParameter) error
	GetParameter(ctx context.Context, name string) (*StoredParameter, error)
	DeleteParameter(ctx context.Context, name string) (deleted bool, err error)
	ListParameterNames(ctx context.Context) ([]string, error)
}
