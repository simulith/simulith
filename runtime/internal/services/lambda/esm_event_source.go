package lambda

import (
	"fmt"
	"strings"
)

type eventSourceKind int

const (
	eventSourceUnknown eventSourceKind = iota
	eventSourceSQS
	eventSourceDynamoDBStream
)

func classifyEventSourceARN(arn string) (eventSourceKind, error) {
	arn = strings.TrimSpace(arn)
	if strings.HasPrefix(arn, "arn:aws:sqs:") {
		return eventSourceSQS, nil
	}
	if strings.HasPrefix(arn, "arn:aws:dynamodb:") &&
		strings.Contains(arn, ":table/") &&
		strings.Contains(arn, "/stream/") {
		return eventSourceDynamoDBStream, nil
	}
	return eventSourceUnknown, fmt.Errorf("EventSourceArn must be an SQS queue ARN or DynamoDB stream ARN")
}
