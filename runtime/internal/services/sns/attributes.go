package sns

import "github.com/simulith/simulith/runtime/internal/state"

// defaultTopicPolicy is a valid empty SNS topic policy document (Terraform provider parses Policy).
const defaultTopicPolicy = `{"Version":"2008-10-17","Id":"__default_policy_ID","Statement":[]}`

func snsTopicAttributes(topic *state.StoredSNSTopic, accountID string) map[string]string {
	fifo := "false"
	contentBased := "false"
	topicARN := ""
	displayName := ""
	if topic != nil {
		topicARN = topic.TopicARN
		displayName = topic.DisplayName
		if topic.Fifo {
			fifo = "true"
		}
		if topic.ContentBasedDeduplication {
			contentBased = "true"
		}
	}
	return map[string]string{
		"TopicArn":                          topicARN,
		"Owner":                             accountID,
		"DisplayName":                       displayName,
		"Policy":                            defaultTopicPolicy,
		"SubscriptionsPending":              "0",
		"SubscriptionsConfirmed":            "0",
		"SubscriptionsDeleted":              "0",
		"DeliveryPolicy":                    "",
		"EffectiveDeliveryPolicy":           "",
		"KmsMasterKeyId":                    "",
		"FifoTopic":                         fifo,
		"ContentBasedDeduplication":         contentBased,
		"TracingConfig":                     "PassThrough",
		"SignatureVersion":                  "1",
		"HttpSuccessFeedbackRoleArn":        "",
		"HttpFailureFeedbackRoleArn":        "",
		"HttpsSuccessFeedbackRoleArn":       "",
		"HttpsFailureFeedbackRoleArn":       "",
		"ApplicationSuccessFeedbackRoleArn": "",
		"ApplicationFailureFeedbackRoleArn": "",
		"SqsSuccessFeedbackRoleArn":         "",
		"SqsFailureFeedbackRoleArn":         "",
		"FirehoseSuccessFeedbackRoleArn":    "",
		"FirehoseFailureFeedbackRoleArn":    "",
		"LambdaSuccessFeedbackRoleArn":      "",
		"LambdaFailureFeedbackRoleArn":      "",
	}
}
