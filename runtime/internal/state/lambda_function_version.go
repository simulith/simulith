package state

import (
	"time"
)

// LambdaFunctionVersion is an immutable published snapshot of a function.
type LambdaFunctionVersion struct {
	FunctionName string
	Version      int
	VersionArn   string
	Description  string
	Runtime      string
	Handler      string
	Role         string
	CodeSize     int64
	CodeSha256   string
	Timeout      int
	MemorySize   int
	CreatedAt    time.Time
}

