package contracts

// QueryOperation describes a Smithy-derived AWS Query operation route.
type QueryOperation struct {
	Name           string // e.g. CreateQueue
	ServiceID      string // e.g. SQS
	EndpointPrefix string // e.g. sqs
	APIVersion     string // e.g. 2012-11-05
	OutputShape    string
}
