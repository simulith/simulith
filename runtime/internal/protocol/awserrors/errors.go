package awserrors

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/contracts"
)

const (
	ShapeValidationException   = "ValidationException"
	ShapeSignatureDoesNotMatch = "SignatureDoesNotMatch"

	headerErrorType = "x-amzn-errortype"

	msgSignatureDoesNotMatch = "The request signature we calculated does not match the signature you provided. Check your AWS Secret Access Key and signing method. Consult the service documentation for details."
)

// Fault is an AWS JSON protocol error response.
type Fault struct {
	ShapeName       string
	HeaderShapeName string // if set, used for x-amzn-errortype (Smithy awsQueryError code)
	Status          int
	Message         string
	Extra           map[string]any
}

// Write serializes fault as an AWS JSON protocol error response.
func Write(w http.ResponseWriter, protocol contracts.JSONProtocol, serviceNS string, fault Fault) {
	if fault.Status == 0 {
		fault.Status = http.StatusBadRequest
	}
	if serviceNS == "" {
		serviceNS = ServiceNamespace("")
	}

	mediaType := protocol.MediaType()
	if mediaType == "" {
		mediaType = contracts.MediaTypeJSON10
		protocol = contracts.JSONProtocol10
	}

	body := map[string]any{
		"__type":  formatType(protocol, serviceNS, fault.ShapeName),
		"message": fault.Message,
	}
	for k, v := range fault.Extra {
		body[k] = v
	}

	payload, _ := json.Marshal(body)

	w.Header().Set("Content-Type", mediaType)
	headerType := fault.ShapeName
	if fault.HeaderShapeName != "" {
		headerType = fault.HeaderShapeName
	}
	w.Header().Set(headerErrorType, headerType)
	w.WriteHeader(fault.Status)
	_, _ = w.Write(payload)
}

// Validation returns a client validation fault (HTTP 400).
func Validation(message string) Fault {
	return Fault{
		ShapeName: ShapeValidationException,
		Status:    http.StatusBadRequest,
		Message:   message,
	}
}

// SignatureDoesNotMatch returns an auth signature fault (HTTP 400).
func SignatureDoesNotMatch() Fault {
	return Fault{
		ShapeName: ShapeSignatureDoesNotMatch,
		Status:    http.StatusBadRequest,
		Message:   msgSignatureDoesNotMatch,
	}
}

// ServiceFault builds a fault for Phase 3 service handlers.
func ServiceFault(shapeName, message string, status int, extra map[string]any) Fault {
	if status == 0 {
		status = http.StatusBadRequest
	}
	return Fault{
		ShapeName: shapeName,
		Status:    status,
		Message:   message,
		Extra:     extra,
	}
}

// ServiceNamespace maps a Smithy endpointPrefix to a service namespace id.
func ServiceNamespace(endpointPrefix string) string {
	switch endpointPrefix {
	case "dynamodb":
		return "com.amazonaws.dynamodb"
	case "ssm":
		return "com.amazonaws.ssm"
	default:
		if endpointPrefix != "" {
			return "com.amazonaws." + endpointPrefix
		}
		return "com.amazonaws.dynamodb"
	}
}

// ServiceNamespaceFromTarget infers service namespace from an X-Amz-Target value.
func ServiceNamespaceFromTarget(target string) string {
	target = strings.TrimSpace(target)
	switch {
	case strings.HasPrefix(target, "DynamoDBStreams_"):
		return "com.amazonaws.dynamodbstreams"
	case strings.HasPrefix(target, "DynamoDB_"):
		return "com.amazonaws.dynamodb"
	case strings.HasPrefix(target, "AmazonSSM."):
		return "com.amazonaws.ssm"
	case strings.HasPrefix(target, "SecretsManager."):
		return "com.amazonaws.secretsmanager"
	case strings.HasPrefix(target, "Route53_2013-04-01."):
		return "com.amazonaws.route53"
	case strings.HasPrefix(target, "AmazonRDSv2014-10-31."):
		return "com.amazonaws.rds"
	case strings.HasPrefix(target, "AWSCognitoIdentityProviderService."):
		return "com.amazonaws.cognito-idp"
	case strings.HasPrefix(target, "AWSEvents."):
		return "com.amazonaws.events"
	case strings.HasPrefix(target, "Logs_20140328."):
		return "com.amazonaws.logs"
	case strings.HasPrefix(target, "TrentService."):
		return "com.amazonaws.kms"
	case strings.HasPrefix(target, "CertificateManager."):
		return "com.amazonaws.acm"
	case strings.HasPrefix(target, "AmazonSQS."):
		return "com.amazonaws.sqs"
	default:
		if dot := strings.Index(target, "."); dot > 0 {
			prefix := target[:dot]
			if strings.EqualFold(prefix, "AmazonSSM") {
				return "com.amazonaws.ssm"
			}
		}
		return "com.amazonaws.dynamodb"
	}
}

// ServiceNamespaceFromProtocol picks a best-effort namespace when target is unavailable.
func ServiceNamespaceFromProtocol(protocol contracts.JSONProtocol) string {
	if protocol == contracts.JSONProtocol11 {
		return "com.amazonaws.ssm"
	}
	return "com.amazonaws.dynamodb"
}

func formatType(protocol contracts.JSONProtocol, serviceNS, shapeName string) string {
	if protocol == contracts.JSONProtocol11 {
		return shapeName
	}
	return serviceNS + "#" + shapeName
}
