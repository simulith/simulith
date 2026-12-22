package sns

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awssns "github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sns/types"
	awssqs "github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "topic-publish-lifecycle", run: scenarioTopicPublishLifecycle},
	{name: "subscribe-sqs-fanout", run: scenarioSubscribeSQSFanout},
	{name: "set-topic-display-name", run: scenarioSetTopicDisplayName},
}

func scenarioTopicPublishLifecycle(env *env) error {
	name := env.topicName("topic")
	defer env.cleanupAWSTopicByName(name)

	simCreate, err := env.sim.CreateTopic(env.ctx, &awssns.CreateTopicInput{Name: aws.String(name)})
	if err != nil {
		return fmt.Errorf("simulith create topic: %w", err)
	}
	topicARN := aws.ToString(simCreate.TopicArn)
	if topicARN == "" {
		return fmt.Errorf("simulith: empty topic arn")
	}

	simList, err := env.sim.ListTopics(env.ctx, &awssns.ListTopicsInput{})
	if err != nil {
		return fmt.Errorf("simulith list topics: %w", err)
	}
	if !topicInList(simList.Topics, topicARN) {
		return fmt.Errorf("simulith: topic %q not listed", topicARN)
	}

	simAttrs, err := env.sim.GetTopicAttributes(env.ctx, &awssns.GetTopicAttributesInput{
		TopicArn: aws.String(topicARN),
	})
	if err != nil {
		return fmt.Errorf("simulith get topic attributes: %w", err)
	}
	if simAttrs.Attributes["TopicArn"] != topicARN {
		return fmt.Errorf("simulith: topic arn attribute mismatch")
	}

	msg := `{"verify":"sns"}`
	simPub, err := env.sim.Publish(env.ctx, &awssns.PublishInput{
		TopicArn: aws.String(topicARN),
		Message:  aws.String(msg),
		Subject:  aws.String("verify"),
	})
	if err != nil {
		return fmt.Errorf("simulith publish: %w", err)
	}
	if aws.ToString(simPub.MessageId) == "" {
		return fmt.Errorf("simulith: empty message id")
	}

	if env.skipAWS {
		if _, err := env.sim.DeleteTopic(env.ctx, &awssns.DeleteTopicInput{TopicArn: aws.String(topicARN)}); err != nil {
			return fmt.Errorf("simulith delete topic: %w", err)
		}
		return assertTopicGoneSim(env, topicARN)
	}

	awsCreate, err := env.aws.CreateTopic(env.ctx, &awssns.CreateTopicInput{Name: aws.String(name)})
	if err != nil {
		return fmt.Errorf("aws create topic: %w", err)
	}
	awsTopicARN := aws.ToString(awsCreate.TopicArn)
	env.registerAWSTopic(awsTopicARN)
	if !strings.HasSuffix(awsTopicARN, ":"+name) {
		return fmt.Errorf("aws: unexpected topic arn %q", awsTopicARN)
	}

	awsList, err := env.aws.ListTopics(env.ctx, &awssns.ListTopicsInput{})
	if err != nil {
		return fmt.Errorf("aws list topics: %w", err)
	}
	if !topicInList(awsList.Topics, awsTopicARN) {
		return fmt.Errorf("aws: topic not listed")
	}

	awsAttrs, err := env.aws.GetTopicAttributes(env.ctx, &awssns.GetTopicAttributesInput{
		TopicArn: aws.String(awsTopicARN),
	})
	if err != nil {
		return fmt.Errorf("aws get topic attributes: %w", err)
	}
	if awsAttrs.Attributes["TopicArn"] != awsTopicARN {
		return fmt.Errorf("aws: topic arn attribute mismatch")
	}
	_ = simAttrs

	awsPub, err := env.aws.Publish(env.ctx, &awssns.PublishInput{
		TopicArn: aws.String(awsTopicARN),
		Message:  aws.String(msg),
	})
	if err != nil {
		return fmt.Errorf("aws publish: %w", err)
	}
	if err := compareOutputs(awsPub, simPub); err != nil {
		return err
	}

	if _, err := env.aws.DeleteTopic(env.ctx, &awssns.DeleteTopicInput{TopicArn: aws.String(awsTopicARN)}); err != nil {
		return fmt.Errorf("aws delete topic: %w", err)
	}
	env.untrackAWSTopic(awsTopicARN)

	if _, err := env.sim.DeleteTopic(env.ctx, &awssns.DeleteTopicInput{TopicArn: aws.String(topicARN)}); err != nil {
		return fmt.Errorf("simulith delete topic: %w", err)
	}
	return assertTopicGoneSim(env, topicARN)
}

func scenarioSetTopicDisplayName(env *env) error {
	name := env.topicName("display")
	display := "simulith verify"
	defer env.cleanupAWSTopicByName(name)

	simCreate, err := env.sim.CreateTopic(env.ctx, &awssns.CreateTopicInput{Name: aws.String(name)})
	if err != nil {
		return fmt.Errorf("simulith create topic: %w", err)
	}
	topicARN := aws.ToString(simCreate.TopicArn)
	if topicARN == "" {
		return fmt.Errorf("simulith: empty topic arn")
	}
	if err := setDisplayName(env.sim, env, topicARN, display); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}

	if env.skipAWS {
		if _, err := env.sim.DeleteTopic(env.ctx, &awssns.DeleteTopicInput{TopicArn: aws.String(topicARN)}); err != nil {
			return fmt.Errorf("simulith delete topic: %w", err)
		}
		return nil
	}

	awsCreate, err := env.aws.CreateTopic(env.ctx, &awssns.CreateTopicInput{Name: aws.String(name)})
	if err != nil {
		return fmt.Errorf("aws create topic: %w", err)
	}
	awsARN := aws.ToString(awsCreate.TopicArn)
	env.registerAWSTopic(awsARN)
	if err := setDisplayName(env.aws, env, awsARN, display); err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	if _, err := env.aws.DeleteTopic(env.ctx, &awssns.DeleteTopicInput{TopicArn: aws.String(awsARN)}); err != nil {
		return fmt.Errorf("aws delete topic: %w", err)
	}
	env.untrackAWSTopic(awsARN)
	if _, err := env.sim.DeleteTopic(env.ctx, &awssns.DeleteTopicInput{TopicArn: aws.String(topicARN)}); err != nil {
		return fmt.Errorf("simulith delete topic: %w", err)
	}
	return nil
}

func setDisplayName(client *awssns.Client, env *env, topicARN, display string) error {
	if _, err := client.SetTopicAttributes(env.ctx, &awssns.SetTopicAttributesInput{
		TopicArn:       aws.String(topicARN),
		AttributeName:  aws.String("DisplayName"),
		AttributeValue: aws.String(display),
	}); err != nil {
		return fmt.Errorf("set topic attributes: %w", err)
	}
	attrs, err := client.GetTopicAttributes(env.ctx, &awssns.GetTopicAttributesInput{
		TopicArn: aws.String(topicARN),
	})
	if err != nil {
		return fmt.Errorf("get topic attributes: %w", err)
	}
	if attrs.Attributes["DisplayName"] != display {
		return fmt.Errorf("display name %q, want %q", attrs.Attributes["DisplayName"], display)
	}
	return nil
}

func scenarioSubscribeSQSFanout(env *env) error {
	if env.simSQS == nil {
		return fmt.Errorf("simulith sqs client required")
	}
	topicName := env.topicName("fanout")
	queueName := env.topicName("q")

	simTopic, err := env.sim.CreateTopic(env.ctx, &awssns.CreateTopicInput{Name: aws.String(topicName)})
	if err != nil {
		return fmt.Errorf("simulith create topic: %w", err)
	}
	topicARN := aws.ToString(simTopic.TopicArn)
	defer func() {
		_, _ = env.sim.DeleteTopic(env.ctx, &awssns.DeleteTopicInput{TopicArn: aws.String(topicARN)})
	}()

	simQueue, err := env.simSQS.CreateQueue(env.ctx, &awssqs.CreateQueueInput{QueueName: aws.String(queueName)})
	if err != nil {
		return fmt.Errorf("simulith create queue: %w", err)
	}
	queueURL := aws.ToString(simQueue.QueueUrl)
	queueARN := queueARNFromURL(env.region, queueURL, queueName)

	subOut, err := env.sim.Subscribe(env.ctx, &awssns.SubscribeInput{
		TopicArn: aws.String(topicARN),
		Protocol: aws.String("sqs"),
		Endpoint: aws.String(queueARN),
	})
	if err != nil {
		return fmt.Errorf("simulith subscribe: %w", err)
	}
	subARN := aws.ToString(subOut.SubscriptionArn)
	if subARN == "" {
		return fmt.Errorf("simulith: empty subscription arn")
	}
	defer func() {
		_, _ = env.sim.Unsubscribe(env.ctx, &awssns.UnsubscribeInput{SubscriptionArn: aws.String(subARN)})
	}()

	listOut, err := env.sim.ListSubscriptionsByTopic(env.ctx, &awssns.ListSubscriptionsByTopicInput{
		TopicArn: aws.String(topicARN),
	})
	if err != nil {
		return fmt.Errorf("simulith list subscriptions: %w", err)
	}
	if len(listOut.Subscriptions) != 1 {
		return fmt.Errorf("simulith: expected 1 subscription, got %d", len(listOut.Subscriptions))
	}

	attrOut, err := env.sim.GetSubscriptionAttributes(env.ctx, &awssns.GetSubscriptionAttributesInput{
		SubscriptionArn: aws.String(subARN),
	})
	if err != nil {
		return fmt.Errorf("simulith get subscription attributes: %w", err)
	}
	if attrOut.Attributes["PendingConfirmation"] != "false" {
		return fmt.Errorf("simulith: PendingConfirmation %q want false", attrOut.Attributes["PendingConfirmation"])
	}
	if attrOut.Attributes["Endpoint"] != queueARN {
		return fmt.Errorf("simulith: subscription Endpoint mismatch")
	}

	body := `{"fanout":true}`
	if _, err := env.sim.Publish(env.ctx, &awssns.PublishInput{
		TopicArn: aws.String(topicARN),
		Message:  aws.String(body),
	}); err != nil {
		return fmt.Errorf("simulith publish: %w", err)
	}

	recv, err := env.simSQS.ReceiveMessage(env.ctx, &awssqs.ReceiveMessageInput{
		QueueUrl:            aws.String(queueURL),
		MaxNumberOfMessages: 1,
		WaitTimeSeconds:     1,
	})
	if err != nil {
		return fmt.Errorf("simulith receive message: %w", err)
	}
	if len(recv.Messages) != 1 {
		return fmt.Errorf("simulith: expected 1 sqs message, got %d", len(recv.Messages))
	}
	var notification struct {
		Type    string `json:"Type"`
		Message string `json:"Message"`
	}
	if err := json.Unmarshal([]byte(aws.ToString(recv.Messages[0].Body)), &notification); err != nil {
		return fmt.Errorf("parse notification: %w", err)
	}
	if notification.Type != "Notification" || notification.Message != body {
		return fmt.Errorf("unexpected notification body: %s", aws.ToString(recv.Messages[0].Body))
	}
	return nil
}

func topicInList(topics []types.Topic, arn string) bool {
	for _, t := range topics {
		if aws.ToString(t.TopicArn) == arn {
			return true
		}
	}
	return false
}

func queueARNFromURL(region, queueURL, queueName string) string {
	_ = queueURL
	return fmt.Sprintf("arn:aws:sqs:%s:000000000000:%s", region, queueName)
}

func assertTopicGoneSim(env *env, topicARN string) error {
	_, err := env.sim.GetTopicAttributes(env.ctx, &awssns.GetTopicAttributesInput{
		TopicArn: aws.String(topicARN),
	})
	if err == nil {
		return fmt.Errorf("simulith: topic still exists after delete")
	}
	var notFound *types.NotFoundException
	if !errors.As(err, &notFound) {
		return fmt.Errorf("simulith get after delete: %w", err)
	}
	return nil
}

func (env *env) cleanupAWSTopic(arn string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil || arn == "" {
		return
	}
	_, err := env.aws.DeleteTopic(env.ctx, &awssns.DeleteTopicInput{TopicArn: aws.String(arn)})
	if err != nil {
		var notFound *types.NotFoundException
		if errors.As(err, &notFound) {
			env.untrackAWSTopic(arn)
			return
		}
		fmt.Fprintf(env.output, "  warn: could not delete AWS topic %q: %v\n", arn, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, arn)
		}
		return
	}
	env.untrackAWSTopic(arn)
}

func (env *env) cleanupAWSTopicByName(name string) {
	if env.skipAWS || env.aws == nil {
		return
	}
	arn := fmt.Sprintf("arn:aws:sns:%s:%s:%s", env.region, "000000000000", name)
	// AWS account id differs — list and find by suffix
	list, err := env.aws.ListTopics(env.ctx, &awssns.ListTopicsInput{})
	if err != nil {
		return
	}
	for _, t := range list.Topics {
		tarn := aws.ToString(t.TopicArn)
		if strings.HasSuffix(tarn, ":"+name) {
			env.cleanupAWSTopic(tarn)
			return
		}
	}
	_ = arn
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
	ok, diff, detail := compare.EqualSNSWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
