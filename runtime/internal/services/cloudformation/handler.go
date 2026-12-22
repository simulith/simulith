package cloudformation

import (
	"net/http"
	"net/url"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

const defaultAccountID = "000000000000"

// HandlerDeps are Simulith stores used to provision CFN resource types.
type HandlerDeps struct {
	IAM    state.IAMStore
	Lambda state.LambdaStore
	APIGW  state.APIGatewayStore
	Events state.EventBridgeStore
	S3         state.S3Store
	Logs       state.CloudWatchLogsStore
	DynamoDB   state.DynamoDBStore
	EC2        state.EC2Store
	ASG        ASGReconciler
}

// Handler serves CloudFormation Query operations.
type Handler struct {
	Store     state.CloudFormationStore
	Engine    *Engine
	Region    string
	AccountID string
}

// NewHandler builds a CloudFormation handler.
func NewHandler(store state.CloudFormationStore, deps HandlerDeps, region, accountID string) *Handler {
	if accountID == "" {
		accountID = defaultAccountID
	}
	if region == "" {
		region = "us-east-1"
	}
	engine := &Engine{
		CFN:            store,
		IAM:            deps.IAM,
		Lambda:         deps.Lambda,
		APIGW:          deps.APIGW,
		Events:         deps.Events,
		S3:             deps.S3,
		Logs:           deps.Logs,
		DynamoDB:       deps.DynamoDB,
		EC2:            deps.EC2,
		ASG:            deps.ASG,
		Region:         region,
		AccountID:      accountID,
		CfnResponses:   newCfnResponseRegistry(),
	}
	return &Handler{Store: store, Engine: engine, Region: region, AccountID: accountID}
}

// SetResponseBaseURL sets the HTTP origin used in custom resource ResponseURL fields (e.g. http://127.0.0.1:4566).
func (h *Handler) SetResponseBaseURL(base string) {
	if h.Engine != nil {
		h.Engine.ResponseBaseURL = stringsTrimRightSlash(base)
	}
}

func stringsTrimRightSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

// ServeOperation handles a supported CloudFormation Query operation.
func (h *Handler) ServeOperation(w http.ResponseWriter, _ *http.Request, op contracts.QueryOperation, values url.Values) bool {
	switch op.Name {
	case "CreateStack":
		h.createStack(w, values)
	case "UpdateStack":
		h.updateStack(w, values)
	case "DeleteStack":
		h.deleteStack(w, values)
	case "DescribeStacks":
		h.describeStacks(w, values)
	case "DescribeStackEvents":
		h.describeStackEvents(w, values)
	case "DescribeStackResources":
		h.describeStackResources(w, values)
	case "DescribeStackResource":
		h.describeStackResource(w, values)
	case "GetTemplate":
		h.getTemplate(w, values)
	case "ValidateTemplate":
		h.validateTemplate(w, values)
	case "ListStackResources":
		h.listStackResources(w, values)
	default:
		return false
	}
	return true
}
