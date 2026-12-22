package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/simulith/simulith/runtime/internal/services/sns"
	"github.com/simulith/simulith/runtime/internal/state"
)

func applySNS(ctx context.Context, store *state.SQLiteStore, fixture SNSFixture, opts ApplyOptions) error {
	if opts.Region == "" {
		opts.Region = "us-east-1"
	}
	if opts.AccountID == "" {
		opts.AccountID = defaultAccountID
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for i, topic := range fixture.Topics {
		name := topic.Name
		if name == "" {
			return fmt.Errorf("sns.topics[%d].name is required", i)
		}
		arn := sns.TopicARN(opts.Region, opts.AccountID, name)
		if _, err := store.GetTopicByARN(ctx, arn); err == nil {
			return fmt.Errorf("sns.topics[%d] %q already exists", i, name)
		} else if err != state.ErrSNSTopicNotFound {
			return fmt.Errorf("sns.topics[%d] %q: %w", i, name, err)
		}
		if err := store.CreateTopic(ctx, name, arn, now); err != nil {
			return fmt.Errorf("sns.topics[%d] %q: %w", i, name, err)
		}
	}
	return nil
}
