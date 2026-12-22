package contracts

// Operation describes a Smithy-derived AWS JSON operation route.
type Operation struct {
	Target       string       // X-Amz-Target value, e.g. DynamoDB_20120810.PutItem
	Name         string       // Operation name, e.g. PutItem
	ServiceID    string       // Smithy service shape id suffix, e.g. DynamoDB_20120810
	EndpointPrefix string     // aws.api#service endpointPrefix when present
	Protocol     JSONProtocol
	OutputShape  string       // Smithy output shape id (for future stub generation)
}
