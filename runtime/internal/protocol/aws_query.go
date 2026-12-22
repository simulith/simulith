package protocol

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/protocol/sigv4"
	"github.com/simulith/simulith/runtime/internal/services/autoscaling"
	"github.com/simulith/simulith/runtime/internal/services/cloudformation"
	"github.com/simulith/simulith/runtime/internal/services/ec2"
	"github.com/simulith/simulith/runtime/internal/services/iam"
	"github.com/simulith/simulith/runtime/internal/services/monitoring"
	"github.com/simulith/simulith/runtime/internal/services/rds"
	"github.com/simulith/simulith/runtime/internal/services/ses"
	"github.com/simulith/simulith/runtime/internal/services/sns"
	"github.com/simulith/simulith/runtime/internal/services/sqs"
)

// AWSQueryHandler serves AWS Query protocol requests (awsQuery / awsQueryCompatible).
type AWSQueryHandler struct {
	Registry *contracts.QueryRegistry
	Logger   *slog.Logger
	SigV4    *sigv4.Verifier
	SQS      *sqs.Handler
	SES      *ses.Handler
	EC2          *ec2.Handler
	Autoscaling  *autoscaling.Handler
	IAM          *iam.Handler
	RDS      *rds.Handler
	CFN         *cloudformation.Handler
	Monitoring  *monitoring.Handler
	SNS         *sns.Handler
}

// NewAWSQueryHandler builds a handler using the default Query registry.
func NewAWSQueryHandler(logger *slog.Logger, auth config.Auth, sqsHandler *sqs.Handler, sesHandler *ses.Handler, ec2Handler *ec2.Handler, iamHandler *iam.Handler) (*AWSQueryHandler, error) {
	reg, err := contracts.DefaultQueryRegistry()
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
	return &AWSQueryHandler{
		Registry: reg,
		Logger:   logger,
		SigV4:    sigv4.NewVerifier(sigv4Cfg),
		SQS:      sqsHandler,
		SES:      sesHandler,
		EC2:      ec2Handler,
		IAM:      iamHandler,
	}, nil
}

// ServeHTTP implements http.Handler for POST / AWS Query requests.
func (h *AWSQueryHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := ReadRequestBody(r)
	if err != nil {
		msg := "Unable to read request body"
		if err == errRequestTooLarge {
			msg = err.Error()
		}
		WriteQueryError(w, contracts.SQSAPIVersion, SenderFault("InvalidParameterValue", msg))
		return
	}
	h.serveWithBody(w, r, body)
}

func (h *AWSQueryHandler) serveWithBody(w http.ResponseWriter, r *http.Request, body []byte) {
	values, err := url.ParseQuery(string(body))
	if err != nil {
		WriteQueryError(w, contracts.SQSAPIVersion, SenderFault("InvalidParameterValue", "Malformed request body"))
		return
	}

	action := strings.TrimSpace(values.Get("Action"))
	if action == "" {
		WriteQueryError(w, contracts.SQSAPIVersion, SenderFault("MissingAction", "Missing Action parameter"))
		return
	}

	op, ok := h.lookupQueryOperation(action, strings.TrimSpace(values.Get("Version")))
	if !ok {
		WriteQueryError(w, contracts.SQSAPIVersion, SenderFault("InvalidAction", "Unknown operation: "+action))
		return
	}

	if err := h.SigV4.Verify(r, body, op.EndpointPrefix); err != nil {
		WriteQueryError(w, op.APIVersion, SenderFault("SignatureDoesNotMatch",
			"The request signature we calculated does not match the signature you provided. Check your AWS Secret Access Key and signing method. Consult the service documentation for details."))
		return
	}

	h.Logger.Info("aws query request",
		"action", action,
		"operation", op.Name,
		"service", op.EndpointPrefix,
	)

	if h.SQS != nil && op.EndpointPrefix == "sqs" {
		if h.SQS.ServeOperation(w, r, op, values) {
			return
		}
	}
	if h.SES != nil && op.EndpointPrefix == "ses" {
		if h.SES.ServeOperation(w, r, op, values) {
			return
		}
	}
	if h.EC2 != nil && op.EndpointPrefix == "ec2" {
		if h.EC2.ServeOperation(w, r, op, values) {
			return
		}
	}
	if h.Autoscaling != nil && op.EndpointPrefix == "autoscaling" {
		if h.Autoscaling.ServeOperation(w, r, op, values) {
			return
		}
	}
	if h.IAM != nil && op.EndpointPrefix == "iam" {
		if h.IAM.ServeOperation(w, r, op, values) {
			return
		}
	}
	if h.RDS != nil && op.EndpointPrefix == "rds" {
		h.serveRDSQuery(w, op, values)
		return
	}
	if h.CFN != nil && op.EndpointPrefix == "cloudformation" {
		if h.CFN.ServeOperation(w, r, op, values) {
			return
		}
	}
	if h.Monitoring != nil && op.EndpointPrefix == "monitoring" {
		if h.Monitoring.ServeOperation(w, r, op, values) {
			return
		}
	}
	if h.SNS != nil && op.EndpointPrefix == "sns" {
		if h.SNS.ServeOperation(w, r, op, values) {
			return
		}
	}
	if op.EndpointPrefix == "sts" && op.Name == "GetCallerIdentity" {
		queryresp.WriteSTSGetCallerIdentity(w)
		return
	}

	WriteQueryError(w, op.APIVersion, SenderFault("InvalidAction", "Operation not implemented: "+action))
}

// lookupQueryOperation resolves Action (+ optional Version) to a Query operation.
// SES and CloudFormation both use Action=GetTemplate; Version disambiguates.
func (h *AWSQueryHandler) lookupQueryOperation(action, version string) (contracts.QueryOperation, bool) {
	if action == "GetTemplate" && version == contracts.CFNAPIVersion {
		return contracts.QueryOperation{
			Name:           "GetTemplate",
			ServiceID:      "CloudFormation",
			EndpointPrefix: "cloudformation",
			APIVersion:     contracts.CFNAPIVersion,
		}, true
	}
	return h.Registry.Lookup(action)
}

// IsAWSQueryRequest reports whether the request should use the Query handler.
func IsAWSQueryRequest(r *http.Request, body []byte) bool {
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/x-www-form-urlencoded") {
		return true
	}
	return len(body) > 0 && bytes.HasPrefix(body, []byte("Action="))
}
