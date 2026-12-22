package lambda

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	defaultESMPollInterval = time.Second
	defaultESMVisibility   = 30
)

// ESMPoller polls SQS queues and DynamoDB Streams, invoking mapped Lambda functions.
type ESMPoller struct {
	handler  *Handler
	sqs      state.SQSStore
	logger   *slog.Logger
	interval time.Duration
}

// StartESMPoller runs background event-source polling until cancel is called.
func (h *Handler) StartESMPoller(parent context.Context, sqs state.SQSStore, logger *slog.Logger) context.CancelFunc {
	if sqs == nil || h.Store == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(parent)
	p := &ESMPoller{
		handler:  h,
		sqs:      sqs,
		logger:   logger,
		interval: defaultESMPollInterval,
	}
	go p.run(ctx)
	return cancel
}

func (p *ESMPoller) run(ctx context.Context) {
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.pollOnce(ctx)
		}
	}
}

func (p *ESMPoller) pollOnce(ctx context.Context) {
	mappings, err := p.handler.Store.ListEnabledEventSourceMappings(ctx)
	if err != nil {
		if p.logger != nil {
			p.logger.Error("lambda esm poller: list mappings failed", "error", err)
		}
		return
	}
	for _, m := range mappings {
		kind, err := classifyEventSourceARN(m.EventSourceArn)
		if err != nil {
			continue
		}
		switch kind {
		case eventSourceSQS:
			p.processSQSMapping(ctx, m)
		case eventSourceDynamoDBStream:
			p.processDynamoDBStreamMapping(ctx, m)
		}
	}
}

func (p *ESMPoller) processSQSMapping(ctx context.Context, m state.EventSourceMapping) {
	queueName, err := parseSQSQueueName(m.EventSourceArn)
	if err != nil {
		return
	}
	messages, err := p.sqs.ReceiveMessages(ctx, queueName, m.BatchSize, defaultESMVisibility, false)
	if err != nil || len(messages) == 0 {
		return
	}

	eventJSON, err := buildSQSEvent(messages, m.EventSourceArn, p.handler.Region)
	if err != nil {
		return
	}

	outcome, err := p.handler.InvokeSync(ctx, m.FunctionName, eventJSON)
	if err != nil {
		if p.logger != nil {
			p.logger.Warn("lambda esm poller: invoke failed",
				"function", m.FunctionName, "queue", queueName, "error", err)
		}
		return
	}
	if outcome.functionErr != "" {
		if p.logger != nil {
			p.logger.Warn("lambda esm poller: handler error",
				"function", m.FunctionName, "queue", queueName, "error", outcome.functionErr)
		}
		return
	}

	for _, msg := range messages {
		if _, err := p.sqs.DeleteMessage(ctx, queueName, msg.ReceiptHandle); err != nil && p.logger != nil {
			p.logger.Warn("lambda esm poller: delete message failed",
				"queue", queueName, "messageId", msg.MessageID, "error", err)
		}
	}
}

func (p *ESMPoller) processDynamoDBStreamMapping(ctx context.Context, m state.EventSourceMapping) {
	if p.handler.DynamoDB == nil {
		return
	}
	records, err := p.handler.DynamoDB.ListDynamoDBStreamRecords(ctx, m.EventSourceArn, m.LastStreamSequence, m.BatchSize)
	if err != nil || len(records) == 0 {
		return
	}

	eventJSON, err := buildDynamoDBStreamEvent(records)
	if err != nil {
		return
	}

	outcome, err := p.handler.InvokeSync(ctx, m.FunctionName, eventJSON)
	if err != nil {
		if p.logger != nil {
			p.logger.Warn("lambda esm poller: dynamodb invoke failed",
				"function", m.FunctionName, "stream", m.EventSourceArn, "error", err)
		}
		return
	}
	if outcome.functionErr != "" {
		if p.logger != nil {
			p.logger.Warn("lambda esm poller: dynamodb handler error",
				"function", m.FunctionName, "stream", m.EventSourceArn, "error", outcome.functionErr)
		}
		return
	}

	lastSeq := records[len(records)-1].SequenceNumber
	if err := p.handler.Store.UpdateEventSourceMappingLastStreamSequence(ctx, m.UUID, lastSeq); err != nil && p.logger != nil {
		p.logger.Warn("lambda esm poller: checkpoint failed",
			"uuid", m.UUID, "sequence", lastSeq, "error", err)
	}
}

func buildSQSEvent(messages []state.StoredMessage, eventSourceARN, region string) ([]byte, error) {
	if region == "" {
		region = defaultRegion
	}
	records := make([]map[string]any, len(messages))
	for i, m := range messages {
		records[i] = map[string]any{
			"messageId":     m.MessageID,
			"receiptHandle": m.ReceiptHandle,
			"body":          m.Body,
			"attributes": map[string]string{
				"ApproximateReceiveCount": fmt.Sprintf("%d", m.ReceiveCount),
			},
			"messageAttributes": map[string]any{},
			"md5OfBody":         m.MD5Body,
			"eventSource":       "aws:sqs",
			"eventSourceARN":    eventSourceARN,
			"awsRegion":         region,
		}
	}
	return json.Marshal(map[string]any{"Records": records})
}

func buildDynamoDBStreamEvent(rows []state.StoredDynamoDBStreamRecord) ([]byte, error) {
	records := make([]json.RawMessage, 0, len(rows))
	for _, row := range rows {
		if len(row.RecordJSON) == 0 {
			continue
		}
		records = append(records, append(json.RawMessage(nil), row.RecordJSON...))
	}
	return json.Marshal(map[string]any{"Records": records})
}
