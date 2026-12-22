package autoscaling

import (
	"net/http"
	"net/url"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/services/ec2"
	"github.com/simulith/simulith/runtime/internal/state"
)

// Handler serves EC2 Auto Scaling Query operations.
type Handler struct {
	Store     state.EC2Store
	Region    string
	AccountID string
	EC2       *ec2.Handler
}

// NewHandler builds an Auto Scaling handler.
func NewHandler(store state.EC2Store, region, accountID string, ec2Handler *ec2.Handler) *Handler {
	if accountID == "" {
		accountID = "000000000000"
	}
	if region == "" {
		region = "us-east-1"
	}
	return &Handler{Store: store, Region: region, AccountID: accountID, EC2: ec2Handler}
}

// ServeOperation handles supported Auto Scaling Query operations.
func (h *Handler) ServeOperation(w http.ResponseWriter, r *http.Request, op contracts.QueryOperation, values url.Values) bool {
	switch op.Name {
	case "CreateAutoScalingGroup":
		h.createAutoScalingGroup(w, values)
	case "UpdateAutoScalingGroup":
		h.updateAutoScalingGroup(w, values)
	case "DeleteAutoScalingGroup":
		h.deleteAutoScalingGroup(w, values)
	case "DescribeAutoScalingGroups":
		h.describeAutoScalingGroups(w, values)
	case "SetDesiredCapacity":
		h.setDesiredCapacity(w, values)
	case "DescribeScalingActivities":
		h.describeScalingActivities(w, values)
	case "DescribeAutoScalingInstances":
		h.describeAutoScalingInstances(w, values)
	default:
		return false
	}
	return true
}