package sqs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
	"github.com/aws/smithy-go"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
	"github.com/simulith/simulith/runtime/internal/verify/fixtures"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "create-get-queue-url", run: scenarioCreateGetQueueURL},
	{name: "send-receive-delete", run: scenarioSendReceiveDelete},
	{name: "get-queue-attributes", run: scenarioGetQueueAttributes},
	{name: "list-queues", run: scenarioListQueues},
	{name: "delete-queue", run: scenarioDeleteQueue},
	{name: "set-queue-attributes", run: scenarioSetQueueAttributes},
	{name: "send-message-batch", run: scenarioSendMessageBatch},
	{name: "delete-message-batch", run: scenarioDeleteMessageBatch},
	{name: "purge-queue", run: scenarioPurgeQueue},
	{name: "change-message-visibility", run: scenarioChangeMessageVisibility},
	{name: "fifo-send-receive-dedup", run: scenarioFIFOSendReceiveDedup},
	{name: "dlq-redrive", run: scenarioDLQRedrive},
	{name: "queue-tags", run: scenarioQueueTags},
	{name: "missing-queue", run: scenarioMissingQueue},
}

func scenarioCreateGetQueueURL(env *env) error {
	q, err := env.provisionQueue("create-url")
	if err != nil {
		return err
	}
	defer env.cleanupSim(q.simURL)
	defer env.cleanupAWS(q.awsURL)

	simOut, err := env.sim.GetQueueUrl(env.ctx, &sqs.GetQueueUrlInput{QueueName: aws.String(q.name)})
	if err != nil {
		return fmt.Errorf("simulith get queue url: %w", err)
	}
	if handled, err := env.finishCompare("GetQueueUrl", simOut, func() (any, error) {
		awsOut, err := env.aws.GetQueueUrl(env.ctx, &sqs.GetQueueUrlInput{QueueName: aws.String(q.name)})
		if err != nil {
			return nil, fmt.Errorf("aws get queue url: %w", err)
		}
		return awsOut, nil
	}); handled {
		return err
	}
	if aws.ToString(simOut.QueueUrl) == "" {
		return fmt.Errorf("simulith: empty queue url")
	}
	return nil
}

func scenarioSendReceiveDelete(env *env) error {
	q, err := env.provisionQueue("send-recv")
	if err != nil {
		return err
	}
	defer env.cleanupSim(q.simURL)
	defer env.cleanupAWS(q.awsURL)

	const body = "simulith-verify-payload"
	if err := sendMessageBoth(env, q, body); err != nil {
		return err
	}

	recvInput := &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(q.simURL),
		MaxNumberOfMessages: 1,
		WaitTimeSeconds:     0,
	}
	simOut, err := env.sim.ReceiveMessage(env.ctx, recvInput)
	if err != nil {
		return fmt.Errorf("simulith receive message: %w", err)
	}
	if len(simOut.Messages) != 1 || aws.ToString(simOut.Messages[0].Body) != body {
		return fmt.Errorf("simulith: expected one message with body %q", body)
	}
	simReceipt := aws.ToString(simOut.Messages[0].ReceiptHandle)
	if simReceipt == "" {
		return fmt.Errorf("simulith: missing receipt handle")
	}

	if _, err := env.finishCompare("ReceiveMessage", simOut, func() (any, error) {
		awsRecv := &sqs.ReceiveMessageInput{
			QueueUrl:            aws.String(q.awsURL),
			MaxNumberOfMessages: 1,
			WaitTimeSeconds:     0,
		}
		awsOut, err := env.aws.ReceiveMessage(env.ctx, awsRecv)
		if err != nil {
			return nil, fmt.Errorf("aws receive message: %w", err)
		}
		if len(awsOut.Messages) == 0 {
			return awsOut, nil
		}
		awsReceipt := aws.ToString(awsOut.Messages[0].ReceiptHandle)
		if _, err := env.aws.DeleteMessage(env.ctx, &sqs.DeleteMessageInput{
			QueueUrl:      aws.String(q.awsURL),
			ReceiptHandle: aws.String(awsReceipt),
		}); err != nil {
			return nil, fmt.Errorf("aws delete message: %w", err)
		}
		return awsOut, nil
	}); err != nil {
		return err
	}

	if _, err := env.sim.DeleteMessage(env.ctx, &sqs.DeleteMessageInput{
		QueueUrl:      aws.String(q.simURL),
		ReceiptHandle: aws.String(simReceipt),
	}); err != nil {
		return fmt.Errorf("simulith delete message: %w", err)
	}
	return nil
}

func scenarioGetQueueAttributes(env *env) error {
	q, err := env.provisionQueue("attrs")
	if err != nil {
		return err
	}
	defer env.cleanupSim(q.simURL)
	defer env.cleanupAWS(q.awsURL)

	input := &sqs.GetQueueAttributesInput{
		QueueUrl: aws.String(q.simURL),
		AttributeNames: []types.QueueAttributeName{
			types.QueueAttributeNameVisibilityTimeout,
			types.QueueAttributeNameDelaySeconds,
		},
	}
	simOut, err := env.sim.GetQueueAttributes(env.ctx, input)
	if err != nil {
		return fmt.Errorf("simulith get queue attributes: %w", err)
	}
	if handled, err := env.finishCompare("GetQueueAttributes", simOut, func() (any, error) {
		awsInput := &sqs.GetQueueAttributesInput{
			QueueUrl:       aws.String(q.awsURL),
			AttributeNames: input.AttributeNames,
		}
		awsOut, err := env.aws.GetQueueAttributes(env.ctx, awsInput)
		if err != nil {
			return nil, fmt.Errorf("aws get queue attributes: %w", err)
		}
		return awsOut, nil
	}); handled {
		return err
	}
	if len(simOut.Attributes) == 0 {
		return fmt.Errorf("simulith: expected attributes")
	}
	return nil
}

type queuePair struct {
	name   string
	simURL string
	awsURL string
}

func scenarioMissingQueue(env *env) error {
	name := env.queueName("missing")
	input := &sqs.GetQueueUrlInput{QueueName: aws.String(name)}
	_, simErr := env.sim.GetQueueUrl(env.ctx, input)
	if err := requireAPICode(simErr, "AWS.SimpleQueueService.NonExistentQueue"); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	_, awsErr := env.aws.GetQueueUrl(env.ctx, input)
	if err := requireAPICode(awsErr, "AWS.SimpleQueueService.NonExistentQueue"); err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	return nil
}

func requireAPICode(err error, code string) error {
	var apiErr smithy.APIError
	if err == nil || !errors.As(err, &apiErr) || apiErr.ErrorCode() != code {
		return fmt.Errorf("expected %s, got %v", code, err)
	}
	return nil
}

func (env *env) queueName(suffix string) string {
	return fmt.Sprintf("%s-%s", env.queueBase, suffix)
}

func (env *env) provisionQueue(suffix string) (*queuePair, error) {
	name := env.queueName(suffix)
	var simOut *sqs.CreateQueueOutput
	if err := runSimWithRetry("create queue", func() error {
		out, err := env.sim.CreateQueue(env.ctx, &sqs.CreateQueueInput{QueueName: aws.String(name)})
		if err != nil {
			return err
		}
		simOut = out
		return nil
	}); err != nil {
		return nil, err
	}
	q := &queuePair{
		name:   name,
		simURL: aws.ToString(simOut.QueueUrl),
	}
	env.registerSimQueue(name, q.simURL)
	if env.skipAWS {
		return q, nil
	}
	awsOut, err := env.aws.CreateQueue(env.ctx, &sqs.CreateQueueInput{QueueName: aws.String(name)})
	if err != nil {
		return nil, fmt.Errorf("aws create queue: %w", err)
	}
	q.awsURL = aws.ToString(awsOut.QueueUrl)
	env.registerAWSQueue(name, q.awsURL)
	return q, nil
}

func sendMessageBoth(env *env, q *queuePair, body string) error {
	if err := runSimWithRetry("send message", func() error {
		_, err := env.sim.SendMessage(env.ctx, &sqs.SendMessageInput{
			QueueUrl:    aws.String(q.simURL),
			MessageBody: aws.String(body),
		})
		return err
	}); err != nil {
		return err
	}
	if env.skipAWS {
		return nil
	}
	if _, err := env.aws.SendMessage(env.ctx, &sqs.SendMessageInput{
		QueueUrl:    aws.String(q.awsURL),
		MessageBody: aws.String(body),
	}); err != nil {
		return fmt.Errorf("aws send message: %w", err)
	}
	return nil
}

func scenarioListQueues(env *env) error {
	q1, err := env.provisionQueue("list-a")
	if err != nil {
		return err
	}
	defer env.cleanupSim(q1.simURL)
	defer env.cleanupAWS(q1.awsURL)

	q2, err := env.provisionQueue("list-b")
	if err != nil {
		return err
	}
	defer env.cleanupSim(q2.simURL)
	defer env.cleanupAWS(q2.awsURL)

	prefix := env.queueBase
	simOut, err := env.sim.ListQueues(env.ctx, &sqs.ListQueuesInput{
		QueueNamePrefix: aws.String(prefix),
	})
	if err != nil {
		return fmt.Errorf("simulith list queues: %w", err)
	}
	if !queueURLsContainNames(simOut.QueueUrls, q1.name, q2.name) {
		return fmt.Errorf("simulith list queues: missing expected queues")
	}
	if env.skipAWS {
		return nil
	}

	awsOut, err := env.aws.ListQueues(env.ctx, &sqs.ListQueuesInput{
		QueueNamePrefix: aws.String(prefix),
	})
	if err != nil {
		return fmt.Errorf("aws list queues: %w", err)
	}
	if !queueURLsContainNames(awsOut.QueueUrls, q1.name, q2.name) {
		return fmt.Errorf("aws list queues: missing expected queues")
	}
	return nil
}

func scenarioDeleteQueue(env *env) error {
	q, err := env.provisionQueue("delete-q")
	if err != nil {
		return err
	}
	defer env.cleanupAWS(q.awsURL)

	if _, err := env.sim.DeleteQueue(env.ctx, &sqs.DeleteQueueInput{QueueUrl: aws.String(q.simURL)}); err != nil {
		return fmt.Errorf("simulith delete queue: %w", err)
	}
	env.untrackSimQueue(q.simURL)

	found, err := listQueuesContainsName(env.ctx, env.sim, q.name)
	if err != nil {
		return fmt.Errorf("simulith list queues after delete: %w", err)
	}
	if found {
		return fmt.Errorf("simulith list queues: %q still present after delete", q.name)
	}
	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.DeleteQueue(env.ctx, &sqs.DeleteQueueInput{QueueUrl: aws.String(q.awsURL)}); err != nil {
		return fmt.Errorf("aws delete queue: %w", err)
	}
	env.untrackAWSQueue(q.awsURL)

	found, err = listQueuesContainsName(env.ctx, env.aws, q.name)
	if err != nil {
		return fmt.Errorf("aws list queues after delete: %w", err)
	}
	if found {
		return fmt.Errorf("aws list queues: %q still present after delete", q.name)
	}
	return nil
}

func scenarioSetQueueAttributes(env *env) error {
	q, err := env.provisionQueue("set-attrs")
	if err != nil {
		return err
	}
	defer env.cleanupSim(q.simURL)
	defer env.cleanupAWS(q.awsURL)

	attrs := map[string]string{"VisibilityTimeout": "45"}
	if _, err := env.sim.SetQueueAttributes(env.ctx, &sqs.SetQueueAttributesInput{
		QueueUrl:   aws.String(q.simURL),
		Attributes: attrs,
	}); err != nil {
		return fmt.Errorf("simulith set queue attributes: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.SetQueueAttributes(env.ctx, &sqs.SetQueueAttributesInput{
			QueueUrl:   aws.String(q.awsURL),
			Attributes: attrs,
		}); err != nil {
			return fmt.Errorf("aws set queue attributes: %w", err)
		}
	}

	input := &sqs.GetQueueAttributesInput{
		QueueUrl: aws.String(q.simURL),
		AttributeNames: []types.QueueAttributeName{
			types.QueueAttributeNameVisibilityTimeout,
		},
	}
	simOut, err := env.sim.GetQueueAttributes(env.ctx, input)
	if err != nil {
		return fmt.Errorf("simulith get queue attributes: %w", err)
	}
	if handled, err := env.finishCompare("GetQueueAttributes", simOut, func() (any, error) {
		awsInput := &sqs.GetQueueAttributesInput{
			QueueUrl:       aws.String(q.awsURL),
			AttributeNames: input.AttributeNames,
		}
		awsOut, err := env.aws.GetQueueAttributes(env.ctx, awsInput)
		if err != nil {
			return nil, fmt.Errorf("aws get queue attributes: %w", err)
		}
		return awsOut, nil
	}); handled {
		return err
	}
	if simOut.Attributes["VisibilityTimeout"] != "45" {
		return fmt.Errorf("simulith visibility timeout: got %q", simOut.Attributes["VisibilityTimeout"])
	}
	return nil
}

func scenarioSendMessageBatch(env *env) error {
	q, err := env.provisionQueue("send-batch")
	if err != nil {
		return err
	}
	defer env.cleanupSim(q.simURL)
	defer env.cleanupAWS(q.awsURL)

	batch := &sqs.SendMessageBatchInput{
		QueueUrl: aws.String(q.simURL),
		Entries: []types.SendMessageBatchRequestEntry{
			{Id: aws.String("1"), MessageBody: aws.String("alpha")},
			{Id: aws.String("2"), MessageBody: aws.String("beta")},
		},
	}
	var simBatch *sqs.SendMessageBatchOutput
	if err := runSimWithRetry("send message batch", func() error {
		out, err := env.sim.SendMessageBatch(env.ctx, batch)
		if err != nil {
			return err
		}
		simBatch = out
		return nil
	}); err != nil {
		return err
	}
	if len(simBatch.Successful) != 2 {
		return fmt.Errorf("simulith send message batch: expected 2 successful, got %d", len(simBatch.Successful))
	}
	if !env.skipAWS {
		awsBatch := &sqs.SendMessageBatchInput{
			QueueUrl: aws.String(q.awsURL),
			Entries:  batch.Entries,
		}
		awsOut, err := env.aws.SendMessageBatch(env.ctx, awsBatch)
		if err != nil {
			return fmt.Errorf("aws send message batch: %w", err)
		}
		if len(awsOut.Successful) != 2 {
			return fmt.Errorf("aws send message batch: expected 2 successful, got %d", len(awsOut.Successful))
		}
	}

	simRecv, err := env.sim.ReceiveMessage(env.ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(q.simURL),
		MaxNumberOfMessages: 2,
		WaitTimeSeconds:     0,
	})
	if err != nil {
		return fmt.Errorf("simulith receive after batch: %w", err)
	}
	if len(simRecv.Messages) != 2 {
		return fmt.Errorf("simulith receive after batch: expected 2 messages, got %d", len(simRecv.Messages))
	}
	if handled, err := env.finishCompare("ReceiveMessage", simRecv, func() (any, error) {
		awsRecv, err := env.aws.ReceiveMessage(env.ctx, &sqs.ReceiveMessageInput{
			QueueUrl:            aws.String(q.awsURL),
			MaxNumberOfMessages: 2,
			WaitTimeSeconds:     0,
		})
		if err != nil {
			return nil, fmt.Errorf("aws receive after batch: %w", err)
		}
		return awsRecv, nil
	}); handled {
		return err
	}
	return nil
}

func scenarioDeleteMessageBatch(env *env) error {
	q, err := env.provisionQueue("del-batch")
	if err != nil {
		return err
	}
	defer env.cleanupSim(q.simURL)
	defer env.cleanupAWS(q.awsURL)

	if err := sendMessageBoth(env, q, "one"); err != nil {
		return err
	}
	if err := sendMessageBoth(env, q, "two"); err != nil {
		return err
	}

	simRecv, err := env.sim.ReceiveMessage(env.ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(q.simURL),
		MaxNumberOfMessages: 2,
		WaitTimeSeconds:     0,
	})
	if err != nil {
		return fmt.Errorf("simulith receive for batch delete: %w", err)
	}
	if len(simRecv.Messages) != 2 {
		return fmt.Errorf("simulith receive for batch delete: expected 2 messages, got %d", len(simRecv.Messages))
	}

	simEntries := make([]types.DeleteMessageBatchRequestEntry, 0, 2)
	for i, msg := range simRecv.Messages {
		simEntries = append(simEntries, types.DeleteMessageBatchRequestEntry{
			Id:            aws.String(fmt.Sprintf("%d", i+1)),
			ReceiptHandle: msg.ReceiptHandle,
		})
	}
	if _, err := env.sim.DeleteMessageBatch(env.ctx, &sqs.DeleteMessageBatchInput{
		QueueUrl: aws.String(q.simURL),
		Entries:  simEntries,
	}); err != nil {
		return fmt.Errorf("simulith delete message batch: %w", err)
	}

	if !env.skipAWS {
		awsRecv, err := env.aws.ReceiveMessage(env.ctx, &sqs.ReceiveMessageInput{
			QueueUrl:            aws.String(q.awsURL),
			MaxNumberOfMessages: 2,
			WaitTimeSeconds:     0,
		})
		if err != nil {
			return fmt.Errorf("aws receive for batch delete: %w", err)
		}
		awsEntries := make([]types.DeleteMessageBatchRequestEntry, 0, len(awsRecv.Messages))
		for i, msg := range awsRecv.Messages {
			awsEntries = append(awsEntries, types.DeleteMessageBatchRequestEntry{
				Id:            aws.String(fmt.Sprintf("%d", i+1)),
				ReceiptHandle: msg.ReceiptHandle,
			})
		}
		if _, err := env.aws.DeleteMessageBatch(env.ctx, &sqs.DeleteMessageBatchInput{
			QueueUrl: aws.String(q.awsURL),
			Entries:  awsEntries,
		}); err != nil {
			return fmt.Errorf("aws delete message batch: %w", err)
		}
	}

	empty, err := env.sim.ReceiveMessage(env.ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(q.simURL),
		MaxNumberOfMessages: 1,
		WaitTimeSeconds:     0,
	})
	if err != nil {
		return fmt.Errorf("simulith receive after batch delete: %w", err)
	}
	if len(empty.Messages) != 0 {
		return fmt.Errorf("simulith receive after batch delete: expected empty queue")
	}
	return nil
}

func scenarioPurgeQueue(env *env) error {
	q, err := env.provisionQueue("purge")
	if err != nil {
		return err
	}
	defer env.cleanupSim(q.simURL)
	defer env.cleanupAWS(q.awsURL)

	if err := sendMessageBoth(env, q, "to-purge"); err != nil {
		return err
	}

	if _, err := env.sim.PurgeQueue(env.ctx, &sqs.PurgeQueueInput{QueueUrl: aws.String(q.simURL)}); err != nil {
		return fmt.Errorf("simulith purge queue: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.PurgeQueue(env.ctx, &sqs.PurgeQueueInput{QueueUrl: aws.String(q.awsURL)}); err != nil {
			return fmt.Errorf("aws purge queue: %w", err)
		}
	}

	empty, err := env.sim.ReceiveMessage(env.ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(q.simURL),
		MaxNumberOfMessages: 1,
		WaitTimeSeconds:     0,
	})
	if err != nil {
		return fmt.Errorf("simulith receive after purge: %w", err)
	}
	if len(empty.Messages) != 0 {
		return fmt.Errorf("simulith receive after purge: expected empty")
	}

	simURL, err := env.sim.GetQueueUrl(env.ctx, &sqs.GetQueueUrlInput{QueueName: aws.String(q.name)})
	if err != nil {
		return fmt.Errorf("simulith get queue url after purge: %w", err)
	}
	if aws.ToString(simURL.QueueUrl) == "" {
		return fmt.Errorf("simulith: empty queue url after purge")
	}
	if handled, err := env.finishCompare("GetQueueUrl", simURL, func() (any, error) {
		awsURL, err := env.aws.GetQueueUrl(env.ctx, &sqs.GetQueueUrlInput{QueueName: aws.String(q.name)})
		if err != nil {
			return nil, fmt.Errorf("aws get queue url after purge: %w", err)
		}
		return awsURL, nil
	}); handled {
		return err
	}
	return nil
}

func scenarioChangeMessageVisibility(env *env) error {
	q, err := env.provisionQueue("change-vis")
	if err != nil {
		return err
	}
	defer env.cleanupSim(q.simURL)
	defer env.cleanupAWS(q.awsURL)

	const body = "visibility-test"
	if err := sendMessageBoth(env, q, body); err != nil {
		return err
	}

	const visSec int32 = 30
	simRecv, err := env.sim.ReceiveMessage(env.ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(q.simURL),
		MaxNumberOfMessages: 1,
		WaitTimeSeconds:     0,
		VisibilityTimeout:   visSec,
	})
	if err != nil {
		return fmt.Errorf("simulith receive for change visibility: %w", err)
	}
	if len(simRecv.Messages) != 1 {
		return fmt.Errorf("simulith receive: expected 1 message, got %d", len(simRecv.Messages))
	}
	simHandle := aws.ToString(simRecv.Messages[0].ReceiptHandle)

	empty, err := env.sim.ReceiveMessage(env.ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(q.simURL),
		MaxNumberOfMessages: 1,
		WaitTimeSeconds:     0,
	})
	if err != nil {
		return fmt.Errorf("simulith receive while hidden: %w", err)
	}
	if len(empty.Messages) != 0 {
		return fmt.Errorf("simulith: message should be hidden after receive")
	}

	if _, err := env.sim.ChangeMessageVisibility(env.ctx, &sqs.ChangeMessageVisibilityInput{
		QueueUrl:          aws.String(q.simURL),
		ReceiptHandle:     aws.String(simHandle),
		VisibilityTimeout: 0,
	}); err != nil {
		return fmt.Errorf("simulith change message visibility: %w", err)
	}

	visible, err := env.sim.ReceiveMessage(env.ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(q.simURL),
		MaxNumberOfMessages: 1,
		WaitTimeSeconds:     0,
	})
	if err != nil {
		return fmt.Errorf("simulith receive after visibility change: %w", err)
	}
	if len(visible.Messages) != 1 || aws.ToString(visible.Messages[0].Body) != body {
		return fmt.Errorf("simulith: expected message visible again with body %q", body)
	}
	if _, err := env.sim.DeleteMessage(env.ctx, &sqs.DeleteMessageInput{
		QueueUrl:      aws.String(q.simURL),
		ReceiptHandle: visible.Messages[0].ReceiptHandle,
	}); err != nil {
		return fmt.Errorf("simulith cleanup delete: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	awsRecv, err := env.aws.ReceiveMessage(env.ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(q.awsURL),
		MaxNumberOfMessages: 1,
		WaitTimeSeconds:     0,
		VisibilityTimeout:   visSec,
	})
	if err != nil {
		return fmt.Errorf("aws receive for change visibility: %w", err)
	}
	if len(awsRecv.Messages) != 1 {
		return fmt.Errorf("aws receive: expected 1 message, got %d", len(awsRecv.Messages))
	}
	awsHandle := aws.ToString(awsRecv.Messages[0].ReceiptHandle)

	if _, err := env.aws.ChangeMessageVisibility(env.ctx, &sqs.ChangeMessageVisibilityInput{
		QueueUrl:          aws.String(q.awsURL),
		ReceiptHandle:     aws.String(awsHandle),
		VisibilityTimeout: 0,
	}); err != nil {
		return fmt.Errorf("aws change message visibility: %w", err)
	}

	awsVisible, err := env.aws.ReceiveMessage(env.ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(q.awsURL),
		MaxNumberOfMessages: 1,
		WaitTimeSeconds:     0,
	})
	if err != nil {
		return fmt.Errorf("aws receive after visibility change: %w", err)
	}
	if len(awsVisible.Messages) != 1 {
		return fmt.Errorf("aws: expected message visible again")
	}
	if _, err := env.aws.DeleteMessage(env.ctx, &sqs.DeleteMessageInput{
		QueueUrl:      aws.String(q.awsURL),
		ReceiptHandle: awsVisible.Messages[0].ReceiptHandle,
	}); err != nil {
		return fmt.Errorf("aws cleanup delete: %w", err)
	}
	return nil
}

func isRetryableSQSVerifyErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "failed to store message") ||
		strings.Contains(msg, "failed to load queue metadata") ||
		strings.Contains(msg, "database is locked") ||
		strings.Contains(msg, "SQLITE_BUSY")
}

func runSimWithRetry(op string, fn func() error) error {
	var lastErr error
	for attempt := 1; attempt <= 5; attempt++ {
		if err := fn(); err != nil {
			lastErr = err
			if attempt < 5 && isRetryableSQSVerifyErr(err) {
				time.Sleep(100 * time.Millisecond)
				continue
			}
			return fmt.Errorf("simulith %s: %w", op, err)
		}
		return nil
	}
	return fmt.Errorf("simulith %s: %w", op, lastErr)
}

func queueURLsContainNames(urls []string, names ...string) bool {
	found := make(map[string]bool, len(names))
	for _, url := range urls {
		for _, name := range names {
			if strings.Contains(url, name) {
				found[name] = true
			}
		}
	}
	for _, name := range names {
		if !found[name] {
			return false
		}
	}
	return true
}

func scenarioFIFOSendReceiveDedup(env *env) error {
	name := env.queueName("fifo") + ".fifo"
	trueStr := "true"
	simCreate, err := env.sim.CreateQueue(env.ctx, &sqs.CreateQueueInput{
		QueueName: aws.String(name),
		Attributes: map[string]string{
			"FifoQueue": "true",
		},
	})
	if err != nil {
		return fmt.Errorf("simulith create fifo queue: %w", err)
	}
	simURL := aws.ToString(simCreate.QueueUrl)
	env.registerSimQueue(name, simURL)
	defer env.cleanupSim(simURL)

	var awsURL string
	if !env.skipAWS {
		awsCreate, err := env.aws.CreateQueue(env.ctx, &sqs.CreateQueueInput{
			QueueName: aws.String(name),
			Attributes: map[string]string{
				"FifoQueue": trueStr,
			},
		})
		if err != nil {
			return fmt.Errorf("aws create fifo queue: %w", err)
		}
		awsURL = aws.ToString(awsCreate.QueueUrl)
		env.registerAWSQueue(name, awsURL)
		defer env.cleanupAWS(awsURL)
	}

	group := "verify-group"
	bodies := []string{"fifo-one", "fifo-two", "fifo-three"}
	for _, body := range bodies {
		_, err := env.sim.SendMessage(env.ctx, &sqs.SendMessageInput{
			QueueUrl:               aws.String(simURL),
			MessageBody:            aws.String(body),
			MessageGroupId:         aws.String(group),
			MessageDeduplicationId: aws.String(body),
		})
		if err != nil {
			return fmt.Errorf("simulith send fifo message: %w", err)
		}
	}
	dupOut, err := env.sim.SendMessage(env.ctx, &sqs.SendMessageInput{
		QueueUrl:               aws.String(simURL),
		MessageBody:            aws.String(bodies[0]),
		MessageGroupId:         aws.String(group),
		MessageDeduplicationId: aws.String(bodies[0]),
	})
	if err != nil {
		return fmt.Errorf("simulith fifo dedup send: %w", err)
	}
	firstID := aws.ToString(dupOut.MessageId)
	if firstID == "" {
		return fmt.Errorf("simulith: empty message id on dedup send")
	}

	recvOut, err := env.sim.ReceiveMessage(env.ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(simURL),
		MaxNumberOfMessages: 3,
		WaitTimeSeconds:     0,
		MessageSystemAttributeNames: []types.MessageSystemAttributeName{
			types.MessageSystemAttributeNameMessageGroupId,
			types.MessageSystemAttributeNameSequenceNumber,
		},
	})
	if err != nil {
		return fmt.Errorf("simulith fifo receive: %w", err)
	}
	if len(recvOut.Messages) != 3 {
		return fmt.Errorf("simulith fifo receive: want 3 messages, got %d", len(recvOut.Messages))
	}
	for i, wantBody := range bodies {
		gotBody := aws.ToString(recvOut.Messages[i].Body)
		if gotBody != wantBody {
			return fmt.Errorf("simulith fifo order: index %d want body %q got %q", i, wantBody, gotBody)
		}
		if recvOut.Messages[i].Attributes[string(types.MessageSystemAttributeNameMessageGroupId)] != group {
			return fmt.Errorf("simulith fifo: missing MessageGroupId on message %d", i)
		}
	}
	return nil
}

func scenarioDLQRedrive(env *env) error {
	const body = "simulith-verify-dlq-redrive"
	dlq, err := env.provisionQueue("dlq")
	if err != nil {
		return err
	}
	defer env.cleanupSim(dlq.simURL)
	defer env.cleanupAWS(dlq.awsURL)

	src, err := env.provisionQueue("src")
	if err != nil {
		return err
	}
	defer env.cleanupSim(src.simURL)
	defer env.cleanupAWS(src.awsURL)

	if err := runDlqRedriveFlow(env.ctx, env.sim, src.simURL, dlq.simURL, body, false); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	if err := runDlqRedriveFlow(env.ctx, env.aws, src.awsURL, dlq.awsURL, body, env.awsRealParity); err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	return nil
}

func waitForMessageOnQueue(ctx context.Context, client *sqs.Client, queueURL, wantBody string, attempts int, delay time.Duration) error {
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		recvOut, err := client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
			QueueUrl:            aws.String(queueURL),
			MaxNumberOfMessages: 1,
			WaitTimeSeconds:     1,
		})
		if err != nil {
			lastErr = fmt.Errorf("receive on source after redrive: %w", err)
		} else if len(recvOut.Messages) == 1 && aws.ToString(recvOut.Messages[0].Body) == wantBody {
			if _, err := client.DeleteMessage(ctx, &sqs.DeleteMessageInput{
				QueueUrl:      aws.String(queueURL),
				ReceiptHandle: recvOut.Messages[0].ReceiptHandle,
			}); err != nil {
				return fmt.Errorf("delete redriven message: %w", err)
			}
			return nil
		} else {
			lastErr = fmt.Errorf("source queue: expected redriven message %q", wantBody)
		}
		if attempt+1 < attempts {
			time.Sleep(delay)
		}
	}
	if lastErr != nil {
		return lastErr
	}
	return fmt.Errorf("source queue: expected redriven message %q", wantBody)
}

func awaitAWSMessageMoveTask(ctx context.Context, client *sqs.Client, dlqArn string) error {
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		listOut, err := client.ListMessageMoveTasks(ctx, &sqs.ListMessageMoveTasksInput{
			SourceArn:  aws.String(dlqArn),
			MaxResults: aws.Int32(1),
		})
		if err != nil {
			return fmt.Errorf("list message move tasks: %w", err)
		}
		if len(listOut.Results) == 0 {
			time.Sleep(500 * time.Millisecond)
			continue
		}
		st := strings.ToUpper(aws.ToString(listOut.Results[0].Status))
		switch st {
		case "COMPLETED":
			return nil
		case "FAILED", "CANCELLED":
			return fmt.Errorf("message move task %s: %s", st, aws.ToString(listOut.Results[0].FailureReason))
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("message move task timed out")
}

func runDlqRedriveFlow(ctx context.Context, client *sqs.Client, srcURL, dlqURL, body string, pollMoveTask bool) error {
	dlqArn, err := queueARN(ctx, client, dlqURL)
	if err != nil {
		return fmt.Errorf("dlq arn: %w", err)
	}
	srcArn, err := queueARN(ctx, client, srcURL)
	if err != nil {
		return fmt.Errorf("source arn: %w", err)
	}
	policyBytes, err := json.Marshal(map[string]any{
		"deadLetterTargetArn": dlqArn,
		"maxReceiveCount":     3,
	})
	if err != nil {
		return fmt.Errorf("redrive policy: %w", err)
	}
	if _, err := client.SetQueueAttributes(ctx, &sqs.SetQueueAttributesInput{
		QueueUrl: aws.String(srcURL),
		Attributes: map[string]string{
			"RedrivePolicy": string(policyBytes),
		},
	}); err != nil {
		return fmt.Errorf("set redrive policy: %w", err)
	}

	if _, err := client.SendMessage(ctx, &sqs.SendMessageInput{
		QueueUrl:    aws.String(dlqURL),
		MessageBody: aws.String(body),
	}); err != nil {
		return fmt.Errorf("send message to dlq: %w", err)
	}

	listOut, err := client.ListDeadLetterSourceQueues(ctx, &sqs.ListDeadLetterSourceQueuesInput{
		QueueUrl: aws.String(dlqURL),
	})
	if err != nil {
		return fmt.Errorf("list dead letter source queues: %w", err)
	}
	if !queueURLInSlice(listOut.QueueUrls, srcURL) {
		return fmt.Errorf("list dead letter sources: missing %q in %v", srcURL, listOut.QueueUrls)
	}

	moveIn := &sqs.StartMessageMoveTaskInput{SourceArn: aws.String(dlqArn)}
	if pollMoveTask {
		moveIn.DestinationArn = aws.String(srcArn)
	}
	moveOut, err := client.StartMessageMoveTask(ctx, moveIn)
	if err != nil {
		return fmt.Errorf("start message move task: %w", err)
	}
	if aws.ToString(moveOut.TaskHandle) == "" {
		return fmt.Errorf("start message move task: empty TaskHandle")
	}
	if pollMoveTask {
		if err := awaitAWSMessageMoveTask(ctx, client, dlqArn); err != nil {
			return err
		}
	}

	if err := waitForMessageOnQueue(ctx, client, srcURL, body, 40, 500*time.Millisecond); err != nil {
		return err
	}

	dlqRecv, err := client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(dlqURL),
		MaxNumberOfMessages: 1,
		WaitTimeSeconds:     0,
	})
	if err != nil {
		return fmt.Errorf("receive on dlq after redrive: %w", err)
	}
	if len(dlqRecv.Messages) != 0 {
		return fmt.Errorf("dlq should be empty after redrive, got %d messages", len(dlqRecv.Messages))
	}
	return nil
}

func scenarioQueueTags(env *env) error {
	q, err := env.provisionQueue("queue-tags")
	if err != nil {
		return err
	}
	defer env.cleanupSim(q.simURL)
	defer env.cleanupAWS(q.awsURL)

	tagInput := &sqs.TagQueueInput{
		QueueUrl: aws.String(q.simURL),
		Tags: map[string]string{
			"Environment": "verify",
			"Purpose":     "queue-tags",
		},
	}
	if _, err := env.sim.TagQueue(env.ctx, tagInput); err != nil {
		return fmt.Errorf("simulith tag queue: %w", err)
	}

	simList, err := env.sim.ListQueueTags(env.ctx, &sqs.ListQueueTagsInput{QueueUrl: aws.String(q.simURL)})
	if err != nil {
		return fmt.Errorf("simulith list queue tags: %w", err)
	}
	if simList.Tags["Environment"] != "verify" || simList.Tags["Purpose"] != "queue-tags" {
		return fmt.Errorf("simulith list queue tags: unexpected %v", simList.Tags)
	}

	if _, err := env.sim.UntagQueue(env.ctx, &sqs.UntagQueueInput{
		QueueUrl: aws.String(q.simURL),
		TagKeys:  []string{"Purpose"},
	}); err != nil {
		return fmt.Errorf("simulith untag queue: %w", err)
	}

	simAfter, err := env.sim.ListQueueTags(env.ctx, &sqs.ListQueueTagsInput{QueueUrl: aws.String(q.simURL)})
	if err != nil {
		return fmt.Errorf("simulith list queue tags after untag: %w", err)
	}
	if _, ok := simAfter.Tags["Purpose"]; ok || simAfter.Tags["Environment"] != "verify" {
		return fmt.Errorf("simulith tags after untag: %v", simAfter.Tags)
	}

	if handled, err := env.finishCompare("ListQueueTags", simAfter, func() (any, error) {
		if _, err := env.aws.TagQueue(env.ctx, &sqs.TagQueueInput{
			QueueUrl: aws.String(q.awsURL),
			Tags:     tagInput.Tags,
		}); err != nil {
			return nil, fmt.Errorf("aws tag queue: %w", err)
		}
		if _, err := env.aws.UntagQueue(env.ctx, &sqs.UntagQueueInput{
			QueueUrl: aws.String(q.awsURL),
			TagKeys:  []string{"Purpose"},
		}); err != nil {
			return nil, fmt.Errorf("aws untag queue: %w", err)
		}
		awsAfter, err := env.aws.ListQueueTags(env.ctx, &sqs.ListQueueTagsInput{QueueUrl: aws.String(q.awsURL)})
		if err != nil {
			return nil, fmt.Errorf("aws list queue tags after untag: %w", err)
		}
		return awsAfter, nil
	}); handled {
		return err
	}
	return nil
}

func queueARN(ctx context.Context, client *sqs.Client, queueURL string) (string, error) {
	out, err := client.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{
		QueueUrl: aws.String(queueURL),
		AttributeNames: []types.QueueAttributeName{
			types.QueueAttributeNameQueueArn,
		},
	})
	if err != nil {
		return "", err
	}
	arn := out.Attributes[string(types.QueueAttributeNameQueueArn)]
	if arn == "" {
		return "", fmt.Errorf("empty QueueArn")
	}
	return arn, nil
}

func queueURLInSlice(urls []string, want string) bool {
	for _, u := range urls {
		if u == want {
			return true
		}
	}
	return false
}

func listQueuesContainsName(ctx context.Context, client *sqs.Client, name string) (bool, error) {
	out, err := client.ListQueues(ctx, &sqs.ListQueuesInput{})
	if err != nil {
		return false, err
	}
	for _, url := range out.QueueUrls {
		if strings.Contains(url, name) {
			return true, nil
		}
	}
	return false, nil
}

// finishCompare compares simOut to AWS. Live runs call awsCall. Replay compares
// the recorded body and does not call AWS. Skip-aws (no fixture) returns handled=false
// so the caller keeps its smoke checks. A nil error with handled=false is success
// for the compare step itself.
func (env *env) finishCompare(op string, simOut any, awsCall func() (any, error)) (bool, error) {
	if env.replaying() {
		if env.fix == nil || !env.fix.HasFixture() {
			return false, nil
		}
		recorded, err := env.fix.Next(op)
		if err != nil {
			return true, err
		}
		simJSON, err := compare.MarshalOutput(simOut)
		if err != nil {
			return true, fmt.Errorf("marshal simulith output: %w", err)
		}
		ok, diff, detail := compare.EqualSQSWithDetail(recorded, fixtures.StabilizeSQS(simJSON))
		if !ok {
			return true, newDiffError(diff, detail)
		}
		return true, nil
	}
	if env.skipAWS {
		return false, nil
	}
	awsOut, err := awsCall()
	if err != nil {
		return true, err
	}
	if err := compareOutputs(awsOut, simOut); err != nil {
		return true, err
	}
	if env.fix != nil && env.fix.Recording() {
		raw, err := compare.MarshalOutput(awsOut)
		if err != nil {
			return true, fmt.Errorf("marshal aws output: %w", err)
		}
		env.fix.Add(op, fixtures.StabilizeSQS(raw))
	}
	return true, nil
}

func compareOutputs(awsOut, simOut any) error {
	awsJSON, err := compare.MarshalOutput(awsOut)
	if err != nil {
		return fmt.Errorf("marshal aws output: %w", err)
	}
	simJSON, err := compare.MarshalOutput(simOut)
	if err != nil {
		return fmt.Errorf("marshal simulith output: %w", err)
	}
	ok, diff, detail := compare.EqualSQSWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
