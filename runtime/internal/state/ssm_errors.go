package state

import "errors"

// ErrParameterNotFound is returned when an SSM parameter name is unknown.
var ErrParameterNotFound = errors.New("ssm parameter not found")
