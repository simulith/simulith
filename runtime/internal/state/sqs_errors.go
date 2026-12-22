package state

import "errors"

// ErrQueueExists is returned when creating a queue that already exists.
var ErrQueueExists = errors.New("sqs queue already exists")

// ErrQueueNotFound is returned when a queue name is unknown.
var ErrQueueNotFound = errors.New("sqs queue not found")

// ErrMessageNotFound is returned when a message id is unknown.
var ErrMessageNotFound = errors.New("sqs message not found")

// ErrInvalidReceiptHandle is returned when a receipt handle cannot be used for delete.
var ErrInvalidReceiptHandle = errors.New("sqs receipt handle invalid")
