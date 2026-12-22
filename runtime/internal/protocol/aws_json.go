package protocol

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/protocol/sigv4"
	"github.com/simulith/simulith/runtime/internal/services/acm"
	"github.com/simulith/simulith/runtime/internal/services/cloudwatch"
	"github.com/simulith/simulith/runtime/internal/services/cognito"
	"github.com/simulith/simulith/runtime/internal/services/costexplorer"
	"github.com/simulith/simulith/runtime/internal/services/dynamodb"
	"github.com/simulith/simulith/runtime/internal/services/eventbridge"
	"github.com/simulith/simulith/runtime/internal/services/kms"
	"github.com/simulith/simulith/runtime/internal/services/rds"
	"github.com/simulith/simulith/runtime/internal/services/route53"
	"github.com/simulith/simulith/runtime/internal/services/secretsmanager"
	"github.com/simulith/simulith/runtime/internal/services/sqs"
	"github.com/simulith/simulith/runtime/internal/services/ssm"
)

const maxRequestBodyBytes = 4 << 20 // 4 MiB

// AWSJSONHandler serves AWS JSON protocol requests (awsJson1_0 / awsJson1_1).
type AWSJSONHandler struct {
	Registry       *contracts.Registry
	Logger         *slog.Logger
	SigV4          *sigv4.Verifier
	DynamoDB       *dynamodb.Handler
	SQS            *sqs.Handler
	SSM            *ssm.Handler
	SecretsManager *secretsmanager.Handler
	KMS            *kms.Handler
	ACM            *acm.Handler
	Route53        *route53.Handler
	RDS            *rds.Handler
	Cognito        *cognito.Handler
	EventBridge    *eventbridge.Handler
	CloudWatchLogs *cloudwatch.Handler
	CostExplorer   *costexplorer.Handler
}

// NewAWSJSONHandler builds a handler using the default Smithy registry.
func NewAWSJSONHandler(logger *slog.Logger, auth config.Auth, ddb *dynamodb.Handler, sqsHandler *sqs.Handler, ssmHandler *ssm.Handler) (*AWSJSONHandler, error) {
	reg, err := contracts.DefaultRegistry()
	if err != nil {
		return nil, err
	}
	if logger == nil {
		logger = slog.Default()
	}
	sigv4Cfg := sigv4.Config{
		ValidateSignatures: auth.ValidateSignatures,
		AccessKeyID:        auth.AccessKeyID,
		SecretAccessKey:    auth.SecretAccessKey,
		Region:             auth.Region,
	}
	return &AWSJSONHandler{
		Registry: reg,
		Logger:   logger,
		SigV4:    sigv4.NewVerifier(sigv4Cfg),
		DynamoDB: ddb,
		SQS:      sqsHandler,
		SSM:      ssmHandler,
	}, nil
}

// ServeHTTP implements http.Handler for POST / AWS JSON requests.
func (h *AWSJSONHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}

	contentType := r.Header.Get("Content-Type")
	protocol := contracts.ParseMediaType(contentType)
	if protocol == contracts.JSONProtocolUnknown {
		ns := awserrors.ServiceNamespaceFromProtocol(contracts.JSONProtocol10)
		awserrors.Write(w, contracts.JSONProtocol10, ns, awserrors.Validation("Unsupported Content-Type: "+contentType))
		return
	}

	target := strings.TrimSpace(r.Header.Get("X-Amz-Target"))
	serviceNS := awserrors.ServiceNamespaceFromTarget(target)
	if target == "" {
		serviceNS = awserrors.ServiceNamespaceFromProtocol(protocol)
		awserrors.Write(w, protocol, serviceNS, awserrors.Validation("Missing X-Amz-Target header"))
		return
	}

	body, err := readRequestBody(r)
	if err != nil {
		msg := "Unable to read request body"
		if err == errRequestTooLarge {
			msg = err.Error()
		}
		awserrors.Write(w, protocol, serviceNS, awserrors.Validation(msg))
		return
	}

	if !json.Valid(body) {
		awserrors.Write(w, protocol, serviceNS, awserrors.Validation("Request body is not valid JSON"))
		return
	}

	if kmsTarget, ok := normalizeKMSTarget(target); ok && h.KMS != nil {
		target = kmsTarget
		op := contracts.Operation{
			Target:         target,
			Name:           strings.TrimPrefix(target, "TrentService."),
			EndpointPrefix: "kms",
			Protocol:       protocol,
		}
		serviceNS = awserrors.ServiceNamespace(op.EndpointPrefix)
		if err := h.SigV4.Verify(r, body, op.EndpointPrefix); err != nil {
			awserrors.Write(w, protocol, serviceNS, awserrors.SignatureDoesNotMatch())
			return
		}
		h.Logger.Info("aws json request",
			"target", target,
			"operation", op.Name,
			"service", op.EndpointPrefix,
		)
		if h.KMS.ServeOperation(w, op, body) {
			return
		}
	}

	if acmTarget, ok := normalizeACMTarget(target); ok && h.ACM != nil {
		target = acmTarget
		op := contracts.Operation{
			Target:         target,
			Name:           strings.TrimPrefix(target, "CertificateManager."),
			EndpointPrefix: "acm",
			Protocol:       protocol,
		}
		serviceNS = awserrors.ServiceNamespace(op.EndpointPrefix)
		if err := h.SigV4.Verify(r, body, op.EndpointPrefix); err != nil {
			awserrors.Write(w, protocol, serviceNS, awserrors.SignatureDoesNotMatch())
			return
		}
		h.Logger.Info("aws json request",
			"target", target,
			"operation", op.Name,
			"service", op.EndpointPrefix,
		)
		if h.ACM.ServeOperation(w, op, body) {
			return
		}
	}

	if smTarget, ok := normalizeSecretsManagerTarget(target); ok && h.SecretsManager != nil {
		target = smTarget
		op := contracts.Operation{
			Target:         target,
			Name:           strings.TrimPrefix(target, "SecretsManager."),
			EndpointPrefix: "secretsmanager",
			Protocol:       protocol,
		}
		serviceNS = awserrors.ServiceNamespace(op.EndpointPrefix)
		if err := h.SigV4.Verify(r, body, op.EndpointPrefix); err != nil {
			awserrors.Write(w, protocol, serviceNS, awserrors.SignatureDoesNotMatch())
			return
		}
		h.Logger.Info("aws json request",
			"target", target,
			"operation", op.Name,
			"service", op.EndpointPrefix,
		)
		if h.SecretsManager.ServeOperation(w, op, body) {
			return
		}
	}

	if route53Target, ok := normalizeRoute53Target(target); ok && h.Route53 != nil {
		target = route53Target
		op := contracts.Operation{
			Target:         target,
			Name:           strings.TrimPrefix(target, "Route53_2013-04-01."),
			EndpointPrefix: "route53",
			Protocol:       protocol,
		}
		serviceNS = awserrors.ServiceNamespace(op.EndpointPrefix)
		if err := h.SigV4.Verify(r, body, op.EndpointPrefix); err != nil {
			awserrors.Write(w, protocol, serviceNS, awserrors.SignatureDoesNotMatch())
			return
		}
		h.Logger.Info("aws json request",
			"target", target,
			"operation", op.Name,
			"service", op.EndpointPrefix,
		)
		if h.Route53.ServeOperation(w, op, body) {
			return
		}
	}

	if rdsTarget, ok := normalizeRDSTarget(target); ok && h.RDS != nil {
		target = rdsTarget
		op := contracts.Operation{
			Target:         target,
			Name:           strings.TrimPrefix(target, "AmazonRDSv2014-10-31."),
			EndpointPrefix: "rds",
			Protocol:       protocol,
		}
		serviceNS = awserrors.ServiceNamespace(op.EndpointPrefix)
		if err := h.SigV4.Verify(r, body, op.EndpointPrefix); err != nil {
			awserrors.Write(w, protocol, serviceNS, awserrors.SignatureDoesNotMatch())
			return
		}
		h.Logger.Info("aws json request",
			"target", target,
			"operation", op.Name,
			"service", op.EndpointPrefix,
		)
		if h.RDS.ServeOperation(w, op, body) {
			return
		}
	}

	if cogTarget, ok := normalizeCognitoTarget(target); ok && h.Cognito != nil {
		target = cogTarget
		op := contracts.Operation{
			Target:         target,
			Name:           strings.TrimPrefix(target, "AWSCognitoIdentityProviderService."),
			EndpointPrefix: "cognito-idp",
			Protocol:       protocol,
		}
		serviceNS = awserrors.ServiceNamespace(op.EndpointPrefix)
		if err := h.SigV4.Verify(r, body, op.EndpointPrefix); err != nil {
			awserrors.Write(w, protocol, serviceNS, awserrors.SignatureDoesNotMatch())
			return
		}
		h.Logger.Info("aws json request",
			"target", target,
			"operation", op.Name,
			"service", op.EndpointPrefix,
		)
		if h.Cognito.ServeOperation(w, op, body) {
			return
		}
	}

	if eventsTarget, ok := normalizeEventsTarget(target); ok && h.EventBridge != nil {
		target = eventsTarget
		op := contracts.Operation{
			Target:         target,
			Name:           strings.TrimPrefix(target, "AWSEvents."),
			EndpointPrefix: "events",
			Protocol:       protocol,
		}
		serviceNS = awserrors.ServiceNamespace(op.EndpointPrefix)
		if err := h.SigV4.Verify(r, body, op.EndpointPrefix); err != nil {
			awserrors.Write(w, protocol, serviceNS, awserrors.SignatureDoesNotMatch())
			return
		}
		h.Logger.Info("aws json request",
			"target", target,
			"operation", op.Name,
			"service", op.EndpointPrefix,
		)
		if h.EventBridge.ServeOperation(w, op, body) {
			return
		}
	}

	if logsTarget, ok := normalizeLogsTarget(target); ok && h.CloudWatchLogs != nil {
		target = logsTarget
		op := contracts.Operation{
			Target:         target,
			Name:           strings.TrimPrefix(target, "Logs_20140328."),
			EndpointPrefix: "logs",
			Protocol:       protocol,
		}
		serviceNS = awserrors.ServiceNamespace(op.EndpointPrefix)
		if err := h.SigV4.Verify(r, body, op.EndpointPrefix); err != nil {
			awserrors.Write(w, protocol, serviceNS, awserrors.SignatureDoesNotMatch())
			return
		}
		h.Logger.Info("aws json request",
			"target", target,
			"operation", op.Name,
			"service", op.EndpointPrefix,
		)
		if h.CloudWatchLogs.ServeOperation(w, op, body) {
			return
		}
	}

	if ceTarget, ok := normalizeCostExplorerTarget(target); ok && h.CostExplorer != nil {
		target = ceTarget
		op := contracts.Operation{
			Target:         target,
			Name:           strings.TrimPrefix(target, "AWSInsightsIndexService."),
			EndpointPrefix: "ce",
			Protocol:       protocol,
		}
		serviceNS = "com.amazonaws.ce"
		if err := h.SigV4.Verify(r, body, op.EndpointPrefix); err != nil {
			awserrors.Write(w, protocol, serviceNS, awserrors.SignatureDoesNotMatch())
			return
		}
		h.Logger.Info("aws json request",
			"target", target,
			"operation", op.Name,
			"service", op.EndpointPrefix,
		)
		if h.CostExplorer.ServeOperation(w, op, body) {
			return
		}
	}

	if streamsTarget, ok := normalizeDynamoDBStreamsTarget(target); ok && h.DynamoDB != nil {
		target = streamsTarget
		op := contracts.Operation{
			Target:         target,
			Name:           strings.TrimPrefix(target, "DynamoDBStreams_20120810."),
			EndpointPrefix: "dynamodb",
			Protocol:       protocol,
		}
		serviceNS = "com.amazonaws.dynamodbstreams"
		if err := h.SigV4.Verify(r, body, op.EndpointPrefix); err != nil {
			awserrors.Write(w, protocol, serviceNS, awserrors.SignatureDoesNotMatch())
			return
		}
		h.Logger.Info("aws json request",
			"target", target,
			"operation", op.Name,
			"service", "dynamodbstreams",
		)
		if h.DynamoDB.ServeStreamsOperation(w, op, body) {
			return
		}
		awserrors.Write(w, protocol, serviceNS, awserrors.Validation("Unknown operation: "+target))
		return
	}

	op, ok := h.Registry.Lookup(target)
	if !ok {
		awserrors.Write(w, protocol, serviceNS, awserrors.Validation("Unknown operation: "+target))
		return
	}
	serviceNS = awserrors.ServiceNamespace(op.EndpointPrefix)
	if op.Protocol != protocol {
		awserrors.Write(w, protocol, serviceNS, awserrors.Validation("Content-Type does not match operation protocol"))
		return
	}

	if err := h.SigV4.Verify(r, body, op.EndpointPrefix); err != nil {
		awserrors.Write(w, protocol, serviceNS, awserrors.SignatureDoesNotMatch())
		return
	}

	h.Logger.Info("aws json request",
		"target", target,
		"operation", op.Name,
		"service", op.EndpointPrefix,
	)

	if h.DynamoDB != nil && op.EndpointPrefix == "dynamodb" {
		if h.DynamoDB.ServeOperation(w, op, body) {
			return
		}
	}

	if h.SQS != nil && op.EndpointPrefix == "sqs" {
		if h.SQS.ServeJSONOperation(w, r, op, body) {
			return
		}
	}

	if h.SSM != nil && op.EndpointPrefix == "ssm" {
		if h.SSM.ServeOperation(w, op, body) {
			return
		}
	}

	response := stubResponse(op)
	w.Header().Set("Content-Type", op.Protocol.MediaType())
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(response)
}

func readRequestBody(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return []byte("{}"), nil
	}
	defer r.Body.Close()

	limited := io.LimitReader(r.Body, maxRequestBodyBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if len(data) > maxRequestBodyBytes {
		return nil, errRequestTooLarge
	}
	if len(data) == 0 {
		return []byte("{}"), nil
	}
	return data, nil
}

var errRequestTooLarge = errorString("Request body too large")

type errorString string

func (e errorString) Error() string { return string(e) }

func normalizeKMSTarget(target string) (string, bool) {
	i := strings.Index(target, ".")
	if i <= 0 {
		return target, false
	}
	prefix := target[:i]
	if !strings.EqualFold(prefix, "TrentService") && !strings.EqualFold(prefix, "kms") {
		return target, false
	}
	op := strings.TrimSpace(target[i+1:])
	if op == "" {
		return target, false
	}
	return "TrentService." + op, true
}

func normalizeACMTarget(target string) (string, bool) {
	i := strings.Index(target, ".")
	if i <= 0 {
		return target, false
	}
	prefix := target[:i]
	if !strings.EqualFold(prefix, "CertificateManager") && !strings.EqualFold(prefix, "acm") {
		return target, false
	}
	op := strings.TrimSpace(target[i+1:])
	if op == "" {
		return target, false
	}
	return "CertificateManager." + op, true
}

func normalizeSecretsManagerTarget(target string) (string, bool) {
	i := strings.Index(target, ".")
	if i <= 0 {
		return target, false
	}
	if !strings.EqualFold(target[:i], "secretsmanager") {
		return target, false
	}
	op := strings.TrimSpace(target[i+1:])
	if op == "" {
		return target, false
	}
	return "SecretsManager." + op, true
}

func normalizeRoute53Target(target string) (string, bool) {
	i := strings.Index(target, ".")
	if i <= 0 {
		return target, false
	}
	prefix := target[:i]
	if !strings.EqualFold(prefix, "Route53_2013-04-01") && !strings.EqualFold(prefix, "route53") {
		return target, false
	}
	op := strings.TrimSpace(target[i+1:])
	if op == "" {
		return target, false
	}
	return "Route53_2013-04-01." + op, true
}

func normalizeRDSTarget(target string) (string, bool) {
	i := strings.Index(target, ".")
	if i <= 0 {
		return target, false
	}
	prefix := target[:i]
	if !strings.EqualFold(prefix, "AmazonRDSv2014-10-31") &&
		!strings.EqualFold(prefix, "rds") &&
		!strings.EqualFold(prefix, "AmazonRDS") {
		return target, false
	}
	op := strings.TrimSpace(target[i+1:])
	if op == "" {
		return target, false
	}
	return "AmazonRDSv2014-10-31." + op, true
}

func normalizeCognitoTarget(target string) (string, bool) {
	i := strings.Index(target, ".")
	if i <= 0 {
		return target, false
	}
	prefix := target[:i]
	if !strings.EqualFold(prefix, "AWSCognitoIdentityProviderService") &&
		!strings.EqualFold(prefix, "cognito-idp") {
		return target, false
	}
	op := strings.TrimSpace(target[i+1:])
	if op == "" {
		return target, false
	}
	return "AWSCognitoIdentityProviderService." + op, true
}

func normalizeEventsTarget(target string) (string, bool) {
	i := strings.Index(target, ".")
	if i <= 0 {
		return target, false
	}
	prefix := target[:i]
	if !strings.EqualFold(prefix, "AWSEvents") && !strings.EqualFold(prefix, "events") {
		return target, false
	}
	op := strings.TrimSpace(target[i+1:])
	if op == "" {
		return target, false
	}
	return "AWSEvents." + op, true
}

func normalizeDynamoDBStreamsTarget(target string) (string, bool) {
	i := strings.Index(target, ".")
	if i <= 0 {
		return target, false
	}
	prefix := target[:i]
	if !strings.EqualFold(prefix, "DynamoDBStreams_20120810") && !strings.EqualFold(prefix, "dynamodbstreams") {
		return target, false
	}
	op := strings.TrimSpace(target[i+1:])
	if op == "" {
		return target, false
	}
	return "DynamoDBStreams_20120810." + op, true
}

func normalizeCostExplorerTarget(target string) (string, bool) {
	i := strings.Index(target, ".")
	if i <= 0 {
		return target, false
	}
	prefix := target[:i]
	if !strings.EqualFold(prefix, "AWSInsightsIndexService") && !strings.EqualFold(prefix, "ce") {
		return target, false
	}
	op := strings.TrimSpace(target[i+1:])
	if op == "" {
		return target, false
	}
	return "AWSInsightsIndexService." + op, true
}

func normalizeLogsTarget(target string) (string, bool) {
	i := strings.Index(target, ".")
	if i <= 0 {
		return target, false
	}
	prefix := target[:i]
	if !strings.EqualFold(prefix, "Logs_20140328") && !strings.EqualFold(prefix, "logs") {
		return target, false
	}
	op := strings.TrimSpace(target[i+1:])
	if op == "" {
		return target, false
	}
	return "Logs_20140328." + op, true
}

// stubResponse returns minimal JSON for a routed operation until service handlers ship.
func stubResponse(_ contracts.Operation) []byte {
	return []byte(`{}`)
}
