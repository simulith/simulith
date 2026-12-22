package cloudformation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

func nestedStackName(parentStackName, logicalID string) string {
	return parentStackName + "-" + logicalID
}

func (e *Engine) createNestedStack(ctx context.Context, eval *EvalContext, logicalID string, props map[string]any) (string, map[string]string, error) {
	parentName := strings.TrimSpace(eval.Parameters["__StackName"])
	if parentName == "" {
		return "", nil, fmt.Errorf("nested stack requires parent stack context")
	}
	parent, err := e.CFN.GetStack(ctx, parentName)
	if err != nil {
		return "", nil, fmt.Errorf("parent stack %q: %w", parentName, err)
	}
	templateBody := stringProp(props, "TemplateBody")
	templateURL := stringProp(props, "TemplateURL")
	if templateBody == "" && templateURL == "" {
		return "", nil, fmt.Errorf("TemplateBody or TemplateURL is required")
	}
	templateBody, err = resolveTemplateBody(ctx, e.S3, templateBody, templateURL)
	if err != nil {
		return "", nil, err
	}
	childTmpl, err := ParseTemplate(templateBody)
	if err != nil {
		return "", nil, err
	}
	if err := validateTemplateDocument(childTmpl); err != nil {
		return "", nil, err
	}
	childName := nestedStackName(parentName, logicalID)
	if _, err := e.CFN.GetStack(ctx, childName); err == nil {
		return "", nil, state.ErrCFNStackAlreadyExists
	} else if err != nil && !errors.Is(err, state.ErrCFNStackNotFound) {
		return "", nil, err
	}
	childParams, err := e.nestedStackParameters(ctx, eval, props)
	if err != nil {
		return "", nil, err
	}
	stackID, err := newStackID()
	if err != nil {
		return "", nil, fmt.Errorf("failed to generate stack id: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	rootName := parent.StackName
	if parent.RootStackName != "" {
		rootName = parent.RootStackName
	}
	child := state.StoredCFNStack{
		StackID:           stackID,
		StackName:         childName,
		StackARN:          stackARN(e.Region, e.AccountID, childName, stackID),
		TemplateBody:      templateBody,
		Parameters:        childParams,
		Capabilities:      append([]string(nil), parent.Capabilities...),
		DisableRollback:   parent.DisableRollback,
		Status:            statusCreateComplete,
		CreationTime:      now,
		LastUpdatedTime:   now,
		ParentStackName:   parentName,
		RootStackName:     rootName,
	}
	if err := e.CFN.CreateStack(ctx, child); err != nil {
		return "", nil, err
	}
	if err := e.CreateStackResources(ctx, child, childTmpl, nil); err != nil {
		_ = e.deleteNestedStackByName(ctx, childName)
		return "", nil, err
	}
	attrs, err := e.evaluateTemplateOutputs(ctx, childName, childTmpl, childParams)
	if err != nil {
		_ = e.deleteNestedStackByName(ctx, childName)
		return "", nil, err
	}
	attrs["StackName"] = childName
	attrs["StackId"] = child.StackARN
	return child.StackARN, attrs, nil
}

func (e *Engine) nestedStackParameters(ctx context.Context, eval *EvalContext, props map[string]any) ([]state.StoredCFNParameter, error) {
	raw, ok := props["Parameters"]
	if !ok || raw == nil {
		return nil, nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("Parameters must be an object")
	}
	var out []state.StoredCFNParameter
	for key, val := range m {
		s, err := eval.Evaluate(val)
		if err != nil {
			return nil, fmt.Errorf("parameter %q: %w", key, err)
		}
		str, ok := s.(string)
		if !ok {
			b, _ := json.Marshal(s)
			str = string(b)
		}
		out = append(out, state.StoredCFNParameter{Key: key, Value: str})
	}
	return out, nil
}

func (e *Engine) evaluateTemplateOutputs(ctx context.Context, stackName string, tmpl *Template, params []state.StoredCFNParameter) (map[string]string, error) {
	if tmpl == nil || len(tmpl.Outputs) == 0 {
		return map[string]string{}, nil
	}
	resources, err := e.CFN.ListStackResources(ctx, stackName)
	if err != nil {
		return nil, err
	}
	physical := map[string]string{}
	attrs := map[string]map[string]string{}
	for _, res := range resources {
		physical[res.LogicalResourceID] = res.PhysicalResourceID
	}
	paramMap := map[string]string{"__StackName": stackName, "__Region": e.Region, "__AccountID": e.AccountID}
	for _, p := range params {
		paramMap[p.Key] = p.Value
	}
	eval := e.evalCtx(ctx, stackName, paramMap, physical, attrs)
	out := map[string]string{}
	for name, def := range tmpl.Outputs {
		val, err := eval.Evaluate(def.Value)
		if err != nil {
			return nil, fmt.Errorf("output %q: %w", name, err)
		}
		str, ok := val.(string)
		if !ok {
			b, _ := json.Marshal(val)
			str = string(b)
		}
		out["Outputs."+name] = str
	}
	return out, nil
}

func (e *Engine) deleteNestedStack(ctx context.Context, physicalResourceID string) error {
	stack, err := e.CFN.GetStack(ctx, physicalResourceID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return nil
		}
		return err
	}
	return e.deleteNestedStackByName(ctx, stack.StackName)
}

func (e *Engine) deleteNestedStackByName(ctx context.Context, name string) error {
	if err := e.DeleteStackResources(ctx, name, nil); err != nil {
		return err
	}
	return e.CFN.DeleteStack(ctx, name)
}
