package cloudformation

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	statusCreateComplete = "CREATE_COMPLETE"
	statusUpdateComplete = "UPDATE_COMPLETE"
	resourceTypeStack    = "AWS::CloudFormation::Stack"
)

func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func enrichStackHierarchy(ctx context.Context, store state.CloudFormationStore, stack *state.StoredCFNStack) {
	if stack == nil {
		return
	}
	if stack.ParentStackName == "" {
		return
	}
	rootName := stack.RootStackName
	if rootName == "" {
		rootName = stack.StackName
	}
	if root, err := store.GetStack(ctx, rootName); err == nil {
		stack.RootStackARN = root.StackARN
	}
	if parent, err := store.GetStack(ctx, stack.ParentStackName); err == nil {
		stack.ParentStackARN = parent.StackARN
	}
}

func cfnDate(iso string) string {
	if iso == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return iso
	}
	return t.UTC().Format("2006-01-02T15:04:05Z")
}

func (h *Handler) createStack(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("StackName"))
	if name == "" {
		writeCFNFault(w, "ValidationError", "StackName is required")
		return
	}
	templateBody := strings.TrimSpace(values.Get("TemplateBody"))
	templateURL := strings.TrimSpace(values.Get("TemplateURL"))
	if templateBody == "" && templateURL == "" {
		writeCFNFault(w, "ValidationError", "TemplateBody or TemplateURL is required")
		return
	}
	ctx := context.Background()
	templateBody, err := resolveTemplateBody(ctx, h.Engine.S3, templateBody, templateURL)
	if err != nil {
		writeCFNFault(w, "ValidationError", err.Error())
		return
	}
	disableRollback := strings.EqualFold(values.Get("DisableRollback"), "true")
	tmpl, err := ParseTemplate(templateBody)
	if err != nil {
		writeCFNFault(w, "ValidationError", err.Error())
		return
	}
	stackID, err := newStackID()
	if err != nil {
		writeCFNFault(w, "InternalFailure", "failed to generate stack id")
		return
	}
	now := nowISO()
	params := parseParameters(values)
	storedParams := make([]state.StoredCFNParameter, 0, len(params))
	for _, p := range params {
		storedParams = append(storedParams, state.StoredCFNParameter{Key: p.Key, Value: p.Value})
	}
	stack := state.StoredCFNStack{
		StackID:         stackID,
		StackName:       name,
		StackARN:        stackARN(h.Region, h.AccountID, name, stackID),
		TemplateBody:    templateBody,
		Parameters:      storedParams,
		Capabilities:    memberValues(values, "Capabilities"),
		DisableRollback: disableRollback,
		Status:          statusCreateComplete,
		StatusReason:    "",
		CreationTime:    now,
		LastUpdatedTime: now,
		RootStackName:   name,
	}
	if err := h.Store.CreateStack(ctx, stack); err != nil {
		storeFault(w, name, err)
		return
	}
	if err := h.Engine.CreateStackResources(ctx, stack, tmpl, nil); err != nil {
		if !disableRollback {
			_ = h.Engine.DeleteStackResources(ctx, name, nil)
			_ = h.Store.DeleteStack(ctx, name)
		}
		writeCFNFault(w, "ValidationError", err.Error())
		return
	}
	if err := h.appendStackEvent(ctx, stack, statusCreateComplete, ""); err != nil {
		writeCFNFault(w, "InternalFailure", "failed to record stack event")
		return
	}
	queryresp.WriteCFNCreateStack(w, stack.StackARN)
}

func (h *Handler) updateStack(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("StackName"))
	if name == "" {
		writeCFNFault(w, "ValidationError", "StackName is required")
		return
	}
	templateBody := strings.TrimSpace(values.Get("TemplateBody"))
	templateURL := strings.TrimSpace(values.Get("TemplateURL"))
	if templateBody == "" && templateURL == "" {
		writeCFNFault(w, "ValidationError", "TemplateBody or TemplateURL is required")
		return
	}
	ctx := context.Background()
	stack, err := h.Store.GetStack(ctx, name)
	if err != nil {
		storeFault(w, name, err)
		return
	}
	name = stack.StackName
	templateBody, err = resolveTemplateBody(ctx, h.Engine.S3, templateBody, templateURL)
	if err != nil {
		writeCFNFault(w, "ValidationError", err.Error())
		return
	}
	tmpl, err := ParseTemplate(templateBody)
	if err != nil {
		writeCFNFault(w, "ValidationError", err.Error())
		return
	}
	params := parseParameters(values)
	storedParams := make([]state.StoredCFNParameter, 0, len(params))
	for _, p := range params {
		storedParams = append(storedParams, state.StoredCFNParameter{Key: p.Key, Value: p.Value})
	}
	now := nowISO()
	preserve, reuse := preserveS3BucketsForUpdate(ctx, h.Store, name, tmpl)
	if err := h.Engine.DeleteStackResources(ctx, name, preserve); err != nil {
		writeCFNFault(w, "ValidationError", err.Error())
		return
	}
	stack, err = h.Store.UpdateStack(ctx, name, templateBody, storedParams, statusUpdateComplete, "", now)
	if err != nil {
		storeFault(w, name, err)
		return
	}
	if err := h.Engine.CreateStackResources(ctx, *stack, tmpl, reuse); err != nil {
		writeCFNFault(w, "ValidationError", err.Error())
		return
	}
	if err := h.appendStackEvent(ctx, *stack, statusUpdateComplete, ""); err != nil {
		writeCFNFault(w, "InternalFailure", "failed to record stack event")
		return
	}
	queryresp.WriteCFNUpdateStack(w, stack.StackARN)
}

// preserveS3BucketsForUpdate keeps S3 buckets (and their objects) when a logical ID
// remains AWS::S3::Bucket across UpdateStack. Serverless uploads deployment artifacts
// before UpdateStack; Simulith's replace-all update must not delete those buckets.
func preserveS3BucketsForUpdate(ctx context.Context, store state.CloudFormationStore, stackName string, newTmpl *Template) (preserve map[string]bool, reuse map[string]string) {
	preserve = map[string]bool{}
	reuse = map[string]string{}
	if newTmpl == nil {
		return preserve, reuse
	}
	existing, err := store.ListStackResources(ctx, stackName)
	if err != nil {
		return preserve, reuse
	}
	for _, res := range existing {
		if res.ResourceType != "AWS::S3::Bucket" {
			continue
		}
		def, ok := newTmpl.Resources[res.LogicalResourceID]
		if !ok || def.Type != "AWS::S3::Bucket" {
			continue
		}
		preserve[res.LogicalResourceID] = true
		if res.PhysicalResourceID != "" {
			reuse[res.LogicalResourceID] = res.PhysicalResourceID
		}
	}
	return preserve, reuse
}

func (h *Handler) deleteStack(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("StackName"))
	if name == "" {
		writeCFNFault(w, "ValidationError", "StackName is required")
		return
	}
	ctx := context.Background()
	stack, err := h.Store.GetStack(ctx, name)
	if err != nil {
		storeFault(w, name, err)
		return
	}
	name = stack.StackName
	if err := h.Engine.DeleteStackResources(ctx, name, nil); err != nil {
		writeCFNFault(w, "ValidationError", err.Error())
		return
	}
	if err := h.Store.DeleteStack(ctx, name); err != nil {
		storeFault(w, name, err)
		return
	}
	_ = stack
	queryresp.WriteCFNDeleteStack(w)
}

func (h *Handler) describeStacks(w http.ResponseWriter, values url.Values) {
	names := memberValues(values, "StackName")
	if name := strings.TrimSpace(values.Get("StackName")); name != "" && len(names) == 0 {
		names = []string{name}
	}
	ctx := context.Background()
	stacks, err := h.Store.ListStacks(ctx, names)
	if err != nil {
		writeCFNFault(w, "InternalFailure", err.Error())
		return
	}
	if len(names) > 0 && len(stacks) == 0 {
		storeFault(w, names[0], state.ErrCFNStackNotFound)
		return
	}
	for i := range stacks {
		enrichStackHierarchy(ctx, h.Store, &stacks[i])
	}
	queryresp.WriteCFNDescribeStacks(w, stacks, cfnDate)
}

func (h *Handler) describeStackEvents(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("StackName"))
	if name == "" {
		writeCFNFault(w, "ValidationError", "StackName is required")
		return
	}
	ctx := context.Background()
	stack, err := h.Store.GetStack(ctx, name)
	if err != nil {
		storeFault(w, name, err)
		return
	}
	events, err := h.Store.ListStackEvents(ctx, stack.StackName)
	if err != nil {
		writeCFNFault(w, "InternalFailure", err.Error())
		return
	}
	queryresp.WriteCFNDescribeStackEvents(w, events, cfnDate)
}

func (h *Handler) describeStackResources(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("StackName"))
	if name == "" {
		writeCFNFault(w, "ValidationError", "StackName is required")
		return
	}
	ctx := context.Background()
	stack, err := h.Store.GetStack(ctx, name)
	if err != nil {
		storeFault(w, name, err)
		return
	}
	resources, err := h.Store.ListStackResources(ctx, stack.StackName)
	if err != nil {
		writeCFNFault(w, "InternalFailure", err.Error())
		return
	}
	queryresp.WriteCFNDescribeStackResources(w, resources)
}

func (h *Handler) describeStackResource(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("StackName"))
	logicalID := strings.TrimSpace(values.Get("LogicalResourceId"))
	if name == "" || logicalID == "" {
		writeCFNFault(w, "ValidationError", "StackName and LogicalResourceId are required")
		return
	}
	ctx := context.Background()
	stack, err := h.Store.GetStack(ctx, name)
	if err != nil {
		storeFault(w, name, err)
		return
	}
	resources, err := h.Store.ListStackResources(ctx, stack.StackName)
	if err != nil {
		writeCFNFault(w, "InternalFailure", err.Error())
		return
	}
	for _, res := range resources {
		if res.LogicalResourceID == logicalID {
			queryresp.WriteCFNDescribeStackResource(w, res)
			return
		}
	}
	writeCFNFault(w, "ValidationError", fmt.Sprintf("Resource %s does not exist for stack %s", logicalID, name))
}

func (h *Handler) getTemplate(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("StackName"))
	if name == "" {
		writeCFNFault(w, "ValidationError", "StackName is required")
		return
	}
	ctx := context.Background()
	stack, err := h.Store.GetStack(ctx, name)
	if err != nil {
		storeFault(w, name, err)
		return
	}
	queryresp.WriteCFNGetTemplate(w, stack.TemplateBody)
}

func (h *Handler) listStackResources(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("StackName"))
	if name == "" {
		writeCFNFault(w, "ValidationError", "StackName is required")
		return
	}
	ctx := context.Background()
	stack, err := h.Store.GetStack(ctx, name)
	if err != nil {
		storeFault(w, name, err)
		return
	}
	resources, err := h.Store.ListStackResources(ctx, stack.StackName)
	if err != nil {
		writeCFNFault(w, "InternalFailure", err.Error())
		return
	}
	queryresp.WriteCFNListStackResources(w, resources)
}

func (h *Handler) appendStackEvent(ctx context.Context, stack state.StoredCFNStack, status, reason string) error {
	eventID, err := newEventID()
	if err != nil {
		return err
	}
	return h.Store.AppendStackEvent(ctx, state.StoredCFNStackEvent{
		EventID:              eventID,
		StackID:              stack.StackARN,
		StackName:            stack.StackName,
		Timestamp:            nowISO(),
		ResourceStatus:       status,
		ResourceType:         resourceTypeStack,
		LogicalResourceID:    stack.StackName,
		PhysicalResourceID:   stack.StackARN,
		ResourceStatusReason: reason,
	})
}

func writeCFNFault(w http.ResponseWriter, code, message string) {
	queryresp.WriteCFNError(w, queryresp.Fault{Type: "Sender", Code: code, Message: message, Status: http.StatusBadRequest})
}

func storeFault(w http.ResponseWriter, stackName string, err error) {
	switch {
	case errors.Is(err, state.ErrCFNStackNotFound):
		msg := "Stack does not exist"
		if stackName != "" {
			msg = "Stack with id " + stackName + " does not exist"
		}
		writeCFNFault(w, "ValidationError", msg)
	case errors.Is(err, state.ErrCFNStackAlreadyExists):
		writeCFNFault(w, "AlreadyExistsException", "Stack already exists")
	default:
		queryresp.WriteCFNError(w, queryresp.Fault{Type: "Sender", Code: "InternalFailure", Message: err.Error(), Status: http.StatusInternalServerError})
	}
}
