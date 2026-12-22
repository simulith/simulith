package sqs

import (
	"context"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

const receivePollInterval = 200 * time.Millisecond

// ReceiveMessagesWithWait receives visible messages, polling until waitSec elapses when empty.
// Client disconnect (ctx cancel) returns empty messages without error.
func ReceiveMessagesWithWait(ctx context.Context, store state.SQSStore, queueName string, max, visibilitySec, waitSec int, fifo bool) ([]state.StoredMessage, error) {
	msgs, err := store.ReceiveMessages(ctx, queueName, max, visibilitySec, fifo)
	if err != nil || len(msgs) > 0 || waitSec <= 0 {
		return msgs, err
	}

	deadline := time.Now().Add(time.Duration(waitSec) * time.Second)
	ticker := time.NewTicker(receivePollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil, nil
		case <-ticker.C:
			msgs, err = store.ReceiveMessages(ctx, queueName, max, visibilitySec, fifo)
			if err != nil {
				return nil, err
			}
			if len(msgs) > 0 || !time.Now().Before(deadline) {
				return msgs, nil
			}
		}
	}
}
