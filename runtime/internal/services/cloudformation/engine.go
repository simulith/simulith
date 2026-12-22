package cloudformation

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	resStatusCreateComplete = "CREATE_COMPLETE"
	resStatusDeleteComplete = "DELETE_COMPLETE"
)

// Engine provisions CFN resources via Simulith stores.
type Engine struct {
	CFN       state.CloudFormationStore
	IAM       state.IAMStore
	Lambda    state.LambdaStore
	LambdaInvoke LambdaInvoker
	APIGW     state.APIGatewayStore
	Events    state.EventBridgeStore
	S3         state.S3Store
	Logs       state.CloudWatchLogsStore
	DynamoDB       state.DynamoDBStore
	EC2            state.EC2Store
	ASG            ASGReconciler
	Region         string
	AccountID      string
	ResponseBaseURL string
	CfnResponses   *CfnResponseRegistry
}

func (e *Engine) evalCtx(ctx context.Context, stackName string, params map[string]string, physical map[string]string, attrs map[string]map[string]string) *EvalContext {
	p := map[string]string{
		"__StackName": stackName,
		"__Region":    e.Region,
		"__AccountID": e.AccountID,
	}
	for k, v := range params {
		p[k] = v
	}
	return &EvalContext{
		Ctx:        ctx,
		Parameters: p,
		Physical:   physical,
		Attributes: attrs,
		NoOp:       map[string]bool{},
	}
}

// CreateStackResources provisions all resources in template order.
// reusePhysical seeds logical→physical IDs kept across UpdateStack (e.g. Serverless deployment buckets).
func (e *Engine) CreateStackResources(ctx context.Context, stack state.StoredCFNStack, tmpl *Template, reusePhysical map[string]string) error {
	order, err := SortResources(tmpl)
	if err != nil {
		return err
	}
	physical := map[string]string{}
	for logicalID, physicalID := range reusePhysical {
		physical[logicalID] = physicalID
	}
	attrs := map[string]map[string]string{}
	params := map[string]string{}
	for _, p := range stack.Parameters {
		params[p.Key] = p.Value
	}
	if tmpl != nil {
		for _, p := range tmpl.Parameters {
			if _, exists := params[p.Key]; exists || p.Default == "" {
				continue
			}
			params[p.Key] = p.Default
		}
	}
	eval := e.evalCtx(ctx, stack.StackName, params, physical, attrs)
	if tmpl != nil {
		eval.Conditions = tmpl.Conditions
	}
	for _, logicalID := range order {
		def := tmpl.Resources[logicalID]
		if def.Condition != "" {
			ok, err := eval.conditionTrue(def.Condition)
			if err != nil {
				return fmt.Errorf("resource %q: %w", logicalID, err)
			}
			if !ok {
				continue
			}
		}
		props, err := eval.evaluateMap(def.Properties)
		if err != nil {
			return fmt.Errorf("resource %q: %w", logicalID, err)
		}
		physicalID, resAttrs, err := e.createResource(ctx, eval, logicalID, def.Type, props)
		if err != nil {
			return fmt.Errorf("resource %q: %w", logicalID, err)
		}
		physical[logicalID] = physicalID
		eval.Physical[logicalID] = physicalID
		for k, v := range resAttrs {
			eval.setAttr(logicalID, k, v)
		}
		propsJSON, _ := json.Marshal(props)
		if err := e.CFN.PutStackResource(ctx, state.StoredCFNStackResource{
			StackName:          stack.StackName,
			LogicalResourceID:  logicalID,
			PhysicalResourceID: physicalID,
			ResourceType:       def.Type,
			Status:             resStatusCreateComplete,
			PropertiesJSON:     string(propsJSON),
		}); err != nil {
			return err
		}
		if err := e.appendResourceEvent(ctx, stack, logicalID, def.Type, physicalID, resStatusCreateComplete, ""); err != nil {
			return err
		}
	}
	return nil
}

// DeleteStackResources removes provisioned AWS resources then stack resource rows.
// preserveLogical skips deleting resources whose logical IDs are set true (UpdateStack bucket retention).
func (e *Engine) DeleteStackResources(ctx context.Context, stackName string, preserveLogical map[string]bool) error {
	resources, err := e.CFN.ListStackResources(ctx, stackName)
	if err != nil {
		return err
	}
	if len(resources) == 0 {
		return nil
	}
	byLogical := make(map[string]state.StoredCFNStackResource, len(resources))
	for _, res := range resources {
		byLogical[res.LogicalResourceID] = res
	}
	var deleteOrder []string
	if stack, err := e.CFN.GetStack(ctx, stackName); err == nil {
		if tmpl, err := ParseTemplate(stack.TemplateBody); err == nil {
			if sorted, err := SortResources(tmpl); err == nil {
				deleteOrder = reverseStrings(sorted)
			}
		}
	}
	seen := map[string]bool{}
	for _, id := range deleteOrder {
		res, ok := byLogical[id]
		if !ok {
			continue
		}
		if err := e.deleteResource(ctx, res, preserveLogical); err != nil {
			return fmt.Errorf("delete %q: %w", res.LogicalResourceID, err)
		}
		seen[id] = true
	}
	for _, res := range resources {
		if seen[res.LogicalResourceID] {
			continue
		}
		if err := e.deleteResource(ctx, res, preserveLogical); err != nil {
			return fmt.Errorf("delete %q: %w", res.LogicalResourceID, err)
		}
	}
	return e.CFN.DeleteStackResources(ctx, stackName)
}

func (e *Engine) appendResourceEvent(ctx context.Context, stack state.StoredCFNStack, logicalID, resType, physicalID, status, reason string) error {
	eventID, err := newEventID()
	if err != nil {
		return err
	}
	return e.CFN.AppendStackEvent(ctx, state.StoredCFNStackEvent{
		EventID:              eventID,
		StackID:              stack.StackARN,
		StackName:            stack.StackName,
		Timestamp:            time.Now().UTC().Format(time.RFC3339),
		ResourceStatus:       status,
		ResourceType:         resType,
		LogicalResourceID:    logicalID,
		PhysicalResourceID:   physicalID,
		ResourceStatusReason: reason,
	})
}

func (c *EvalContext) evaluateMap(in map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(in))
	for k, v := range in {
		ev, err := c.Evaluate(v)
		if err != nil {
			return nil, err
		}
		if isAbsent(ev) {
			continue
		}
		out[k] = ev
	}
	return out, nil
}

func (e *Engine) createResource(ctx context.Context, eval *EvalContext, logicalID, resType string, props map[string]any) (string, map[string]string, error) {
	switch resType {
	case "AWS::IAM::Role":
		return e.createIAMRole(ctx, logicalID, props)
	case "AWS::IAM::Policy":
		return e.createIAMPolicy(ctx, logicalID, props)
	case "AWS::Lambda::Function":
		return e.createLambdaFunction(ctx, eval, logicalID, props)
	case "AWS::Lambda::Permission":
		return e.createLambdaPermission(ctx, logicalID, props)
	case "AWS::Lambda::LayerVersion":
		return e.createLambdaLayer(ctx, eval, props)
	case "AWS::Lambda::Version":
		return e.createLambdaVersion(ctx, props)
	case "AWS::Lambda::Url":
		return e.createLambdaUrl(ctx, props)
	case "AWS::ApiGateway::RestApi":
		return e.createRestAPI(ctx, logicalID, props)
	case "AWS::ApiGateway::Resource":
		return e.createAPIGWResource(ctx, props)
	case "AWS::ApiGateway::Method":
		return e.createAPIGWMethod(ctx, logicalID, props)
	case "AWS::ApiGateway::Authorizer":
		return e.createAPIGWAuthorizer(ctx, props)
	case "AWS::ApiGateway::Deployment":
		return e.createAPIGWDeployment(ctx, props)
	case "AWS::ApiGateway::Stage":
		return e.createAPIGWStage(ctx, props)
	case "AWS::Events::Rule":
		return e.createEventsRule(ctx, logicalID, props)
	case "AWS::S3::Bucket":
		return e.createS3Bucket(ctx, eval, logicalID, props)
	case "AWS::S3::BucketPolicy":
		return e.createS3BucketPolicy(ctx, props)
	case "AWS::Logs::LogGroup":
		return e.createLogsLogGroup(ctx, props)
	case "AWS::DynamoDB::Table":
		return e.createDynamoDBTable(ctx, logicalID, props)
	case "AWS::EC2::LaunchTemplate":
		return e.createEC2LaunchTemplate(ctx, logicalID, props)
	case "AWS::EC2::Instance":
		return e.createEC2Instance(ctx, logicalID, props)
	case "AWS::AutoScaling::AutoScalingGroup":
		return e.createAutoScalingGroup(ctx, props)
	case "AWS::ApiGateway::GatewayResponse":
		return e.createAPIGWGatewayResponse(ctx, props)
	case "AWS::CloudFormation::Stack":
		return e.createNestedStack(ctx, eval, logicalID, props)
	case "AWS::CloudFormation::CustomResource":
		return e.createCustomResource(ctx, eval, logicalID, resType, props)
	default:
		if strings.HasPrefix(resType, "Custom::") {
			return e.createCustomResource(ctx, eval, logicalID, resType, props)
		}
		if isPermissiveNoOpType(resType) {
			return e.createPermissiveNoOp(eval, logicalID)
		}
		return "", nil, fmt.Errorf("unsupported resource type %s", resType)
	}
}

func isPermissiveNoOpType(resType string) bool {
	switch resType {
	case "AWS::CDK::Metadata",
		"AWS::CloudFormation::WaitCondition",
		"AWS::CloudFormation::WaitConditionHandle":
		return true
	default:
		return strings.HasPrefix(resType, "Custom::")
	}
}

func (e *Engine) createPermissiveNoOp(eval *EvalContext, logicalID string) (string, map[string]string, error) {
	id := "noop-" + logicalID
	if eval != nil {
		if eval.NoOp == nil {
			eval.NoOp = map[string]bool{}
		}
		eval.NoOp[logicalID] = true
	}
	return id, map[string]string{"Arn": id}, nil
}

func (e *Engine) deleteResource(ctx context.Context, res state.StoredCFNStackResource, preserveLogical map[string]bool) error {
	if preserveLogical != nil && preserveLogical[res.LogicalResourceID] {
		return nil
	}
	var err error
	switch res.ResourceType {
	case "AWS::IAM::Policy":
		return e.deleteIAMPolicy(ctx, res)
	case "AWS::IAM::Role":
		name := iamRoleNameFromARN(res.PhysicalResourceID)
		if name == "" {
			return nil
		}
		policies, listErr := e.IAM.ListRolePolicies(ctx, name)
		if listErr != nil && !errors.Is(listErr, state.ErrIAMRoleNotFound) {
			return listErr
		}
		for _, policyName := range policies {
			if err := e.IAM.DeleteRolePolicy(ctx, name, policyName); err != nil {
				return err
			}
		}
		err = e.IAM.DeleteRole(ctx, name)
	case "AWS::Lambda::Function":
		name := lambdaNameFromARN(res.PhysicalResourceID)
		if name == "" {
			return nil
		}
		err = e.Lambda.DeleteFunction(ctx, name)
	case "AWS::Lambda::Permission":
		var props struct {
			FunctionName string `json:"FunctionName"`
		}
		_ = json.Unmarshal([]byte(res.PropertiesJSON), &props)
		fn := lambdaNameFromARN(props.FunctionName)
		if fn == "" {
			fn = props.FunctionName
		}
		err = e.Lambda.DeletePermission(ctx, fn, res.LogicalResourceID)
	case "AWS::Lambda::LayerVersion":
		layer, ver, ok := parseLayerARN(res.PhysicalResourceID)
		if !ok {
			return nil
		}
		err = e.Lambda.DeleteLayerVersion(ctx, layer, ver)
	case "AWS::Lambda::Version":
		fn, ver, ok := parseFunctionVersionARN(res.PhysicalResourceID)
		if !ok {
			return nil
		}
		err = e.Lambda.DeleteFunctionVersion(ctx, fn, ver)
	case "AWS::Lambda::Url":
		var props struct {
			TargetFunctionArn string `json:"TargetFunctionArn"`
		}
		_ = json.Unmarshal([]byte(res.PropertiesJSON), &props)
		fn := lambdaNameFromARN(props.TargetFunctionArn)
		if fn == "" {
			fn = props.TargetFunctionArn
		}
		if fn == "" {
			return nil
		}
		err = e.Lambda.DeleteFunctionURL(ctx, fn)
	case "AWS::ApiGateway::RestApi":
		err = e.APIGW.DeleteRestAPI(ctx, res.PhysicalResourceID)
	case "AWS::ApiGateway::Resource":
		var props struct {
			RestApiId string `json:"RestApiId"`
		}
		_ = json.Unmarshal([]byte(res.PropertiesJSON), &props)
		err = e.APIGW.DeleteResource(ctx, props.RestApiId, res.PhysicalResourceID)
	case "AWS::ApiGateway::Method":
		var props struct {
			RestApiId  string `json:"RestApiId"`
			ResourceId string `json:"ResourceId"`
			HttpMethod string `json:"HttpMethod"`
		}
		_ = json.Unmarshal([]byte(res.PropertiesJSON), &props)
		_ = ignoreDeleteNotFound(e.APIGW.DeleteIntegration(ctx, props.RestApiId, props.ResourceId, props.HttpMethod))
		err = e.APIGW.DeleteMethod(ctx, props.RestApiId, props.ResourceId, props.HttpMethod)
	case "AWS::ApiGateway::Authorizer":
		var props struct {
			RestApiId string `json:"RestApiId"`
		}
		_ = json.Unmarshal([]byte(res.PropertiesJSON), &props)
		err = e.APIGW.DeleteAuthorizer(ctx, props.RestApiId, res.PhysicalResourceID)
	case "AWS::ApiGateway::Deployment":
		var props struct {
			RestApiId string `json:"RestApiId"`
			StageName string `json:"StageName"`
		}
		_ = json.Unmarshal([]byte(res.PropertiesJSON), &props)
		if props.StageName != "" && props.RestApiId != "" {
			_ = ignoreDeleteNotFound(e.APIGW.DeleteStage(ctx, props.RestApiId, props.StageName))
		}
		if props.RestApiId != "" {
			err = e.APIGW.DeleteDeployment(ctx, props.RestApiId, res.PhysicalResourceID)
		}
	case "AWS::ApiGateway::Stage":
		var props struct {
			RestApiId string `json:"RestApiId"`
			StageName string `json:"StageName"`
		}
		_ = json.Unmarshal([]byte(res.PropertiesJSON), &props)
		err = e.APIGW.DeleteStage(ctx, props.RestApiId, props.StageName)
	case "AWS::Events::Rule":
		name := res.PhysicalResourceID
		if strings.Contains(name, ":rule/") {
			name = name[strings.LastIndex(name, "/")+1:]
		}
		_, err = e.Events.DeleteRule(ctx, state.DefaultEventBridgeBusName, name)
	case "AWS::S3::Bucket":
		name := res.PhysicalResourceID
		if name == "" {
			return nil
		}
		if emptyErr := e.emptyS3Bucket(ctx, name); emptyErr != nil {
			return emptyErr
		}
		err = e.S3.DeleteBucket(ctx, name)
	case "AWS::S3::BucketPolicy":
		bucket := res.PhysicalResourceID
		if bucket == "" {
			return nil
		}
		err = e.S3.DeleteBucketPolicy(ctx, bucket)
	case "AWS::Logs::LogGroup":
		name := res.PhysicalResourceID
		if name == "" {
			return nil
		}
		if e.Logs == nil {
			return nil
		}
		_, err = e.Logs.DeleteLogGroup(ctx, name)
	case "AWS::DynamoDB::Table":
		name := res.PhysicalResourceID
		if name == "" {
			return nil
		}
		if e.DynamoDB == nil {
			return nil
		}
		err = e.DynamoDB.DeleteTable(ctx, name)
	case "AWS::EC2::LaunchTemplate":
		return e.deleteEC2LaunchTemplateCFN(ctx, res.PhysicalResourceID)
	case "AWS::EC2::Instance":
		return e.deleteEC2InstanceCFN(ctx, res.PhysicalResourceID)
	case "AWS::AutoScaling::AutoScalingGroup":
		return e.deleteAutoScalingGroupCFN(ctx, res.PhysicalResourceID)
	case "AWS::ApiGateway::GatewayResponse":
		// CORS gateway responses — metadata-only for Serverless deploy.
		return nil
	case "AWS::CloudFormation::Stack":
		return e.deleteNestedStack(ctx, res.PhysicalResourceID)
	case "AWS::CloudFormation::CustomResource":
		return e.deleteCustomResource(ctx, res)
	default:
		if strings.HasPrefix(res.ResourceType, "Custom::") {
			return e.deleteCustomResource(ctx, res)
		}
		return nil
	}
	return ignoreDeleteNotFound(err)
}

func ignoreDeleteNotFound(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, state.ErrIAMRoleNotFound),
		errors.Is(err, state.ErrIAMInlinePolicyNotFound),
		errors.Is(err, state.ErrFunctionNotFound),
		errors.Is(err, state.ErrPermissionNotFound),
		errors.Is(err, state.ErrLayerNotFound),
		errors.Is(err, state.ErrFunctionVersionNotFound),
		errors.Is(err, state.ErrRestAPINotFound),
		errors.Is(err, state.ErrResourceNotFound),
		errors.Is(err, state.ErrMethodNotFound),
		errors.Is(err, state.ErrAuthorizerNotFound),
		errors.Is(err, state.ErrIntegrationNotFound),
		errors.Is(err, state.ErrDeploymentNotFound),
		errors.Is(err, state.ErrStageNotFound),
		errors.Is(err, state.ErrEventBridgeRuleNotFound),
		errors.Is(err, state.ErrS3BucketNotFound),
		errors.Is(err, state.ErrCloudWatchLogGroupNotFound),
		errors.Is(err, state.ErrTableNotFound):
		return nil
	default:
		return err
	}
}

func (e *Engine) createIAMRole(ctx context.Context, logicalID string, props map[string]any) (string, map[string]string, error) {
	name := stringProp(props, "RoleName")
	if name == "" {
		name = generatedPhysicalName(logicalID)
	}
	doc := propJSONString(props, "AssumeRolePolicyDocument")
	if doc == "" {
		return "", nil, fmt.Errorf("AssumeRolePolicyDocument required")
	}
	path := stringProp(props, "Path")
	roleID, err := newIAMRoleID()
	if err != nil {
		return "", nil, err
	}
	arn := iamRoleARN(e.AccountID, path, name)
	role := state.StoredIAMRole{
		Name:                name,
		Path:                normalizeIAMPath(path),
		RoleID:              roleID,
		ARN:                 arn,
		AssumeRolePolicyDoc: doc,
		Description:         stringProp(props, "Description"),
		CreatedAt:           time.Now().UTC().Format(time.RFC3339),
	}
	if err := e.IAM.CreateRole(ctx, role); err != nil {
		return "", nil, err
	}
	if inline, ok := props["Policies"].([]any); ok {
		for i, item := range inline {
			pm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			pname := stringProp(pm, "PolicyName")
			if pname == "" {
				pname = fmt.Sprintf("inline-%d", i)
			}
			pdoc := propJSONString(pm, "PolicyDocument")
			if pdoc == "" {
				continue
			}
			_ = e.IAM.PutRolePolicy(ctx, state.StoredIAMRoleInlinePolicy{
				RoleName:   name,
				PolicyName: pname,
				Document:   pdoc,
			})
		}
	}
	return arn, map[string]string{"Arn": arn}, nil
}

func (e *Engine) createIAMPolicy(ctx context.Context, logicalID string, props map[string]any) (string, map[string]string, error) {
	if e.IAM == nil {
		return "", nil, fmt.Errorf("IAM store required for AWS::IAM::Policy")
	}
	policyName := stringProp(props, "PolicyName")
	if policyName == "" {
		policyName = generatedPhysicalName(logicalID)
	}
	doc := propJSONString(props, "PolicyDocument")
	if doc == "" {
		return "", nil, fmt.Errorf("PolicyDocument required")
	}
	roles := stringListProp(props, "Roles")
	if len(roles) == 0 {
		return "", nil, fmt.Errorf("Roles required for AWS::IAM::Policy")
	}
	var first string
	for _, role := range roles {
		name := iamRoleNameFromARN(role)
		if name == "" {
			continue
		}
		if first == "" {
			first = name
		}
		if err := e.IAM.PutRolePolicy(ctx, state.StoredIAMRoleInlinePolicy{
			RoleName:   name,
			PolicyName: policyName,
			Document:   doc,
		}); err != nil {
			return "", nil, err
		}
	}
	if first == "" {
		return "", nil, fmt.Errorf("Roles required for AWS::IAM::Policy")
	}
	return first + "/" + policyName, nil, nil
}

func (e *Engine) deleteIAMPolicy(ctx context.Context, res state.StoredCFNStackResource) error {
	if e.IAM == nil {
		return nil
	}
	var props struct {
		PolicyName string   `json:"PolicyName"`
		Roles      []string `json:"Roles"`
	}
	_ = json.Unmarshal([]byte(res.PropertiesJSON), &props)
	policyName := props.PolicyName
	if policyName == "" {
		if i := strings.LastIndex(res.PhysicalResourceID, "/"); i >= 0 {
			policyName = res.PhysicalResourceID[i+1:]
		}
	}
	for _, role := range props.Roles {
		name := iamRoleNameFromARN(role)
		if name == "" || policyName == "" {
			continue
		}
		if err := e.IAM.DeleteRolePolicy(ctx, name, policyName); err != nil {
			if ign := ignoreDeleteNotFound(err); ign != nil {
				return ign
			}
		}
	}
	return nil
}

func (e *Engine) createLambdaFunction(ctx context.Context, eval *EvalContext, logicalID string, props map[string]any) (string, map[string]string, error) {
	name := stringProp(props, "FunctionName")
	if name == "" {
		name = generatedPhysicalName(logicalID)
	}
	zipBytes, err := lambdaZipFromProps(eval, props, e.S3)
	if err != nil {
		return "", nil, err
	}
	if err := writeLambdaFunctionCode(e.Lambda, name, zipBytes); err != nil {
		return "", nil, err
	}
	sum := sha256.Sum256(zipBytes)
	codeSha256 := base64.StdEncoding.EncodeToString(sum[:])
	timeout := intProp(props, "Timeout", 3)
	memory := intProp(props, "MemorySize", 128)
	env := map[string]string{}
	if ev, ok := props["Environment"].(map[string]any); ok {
		if vars, ok := ev["Variables"].(map[string]any); ok {
			for k, v := range vars {
				env[k] = fmt.Sprint(v)
			}
		}
	}
	var layers []string
	if arr, ok := props["Layers"].([]any); ok {
		for _, item := range arr {
			layers = append(layers, fmt.Sprint(item))
		}
	}
	fn := state.LambdaFunction{
		FunctionName: name,
		FunctionArn:  lambdaFunctionARN(e.Region, e.AccountID, name),
		Runtime:      stringProp(props, "Runtime"),
		Handler:      stringProp(props, "Handler"),
		Role:         stringProp(props, "Role"),
		Description:  stringProp(props, "Description"),
		CodeSize:     int64(len(zipBytes)),
		CodeSha256:   codeSha256,
		Timeout:      timeout,
		MemorySize:   memory,
		Environment:  env,
		Layers:       layers,
		State:        "Active",
		RevisionID:   newLambdaRevisionID(),
		LastModified: time.Now().UTC(),
	}
	if err := e.Lambda.CreateFunction(ctx, fn); err != nil {
		return "", nil, err
	}
	return fn.FunctionArn, map[string]string{"Arn": fn.FunctionArn}, nil
}

func (e *Engine) createLambdaPermission(ctx context.Context, logicalID string, props map[string]any) (string, map[string]string, error) {
	fnName := stringProp(props, "FunctionName")
	fn := lambdaNameFromARN(fnName)
	if fn == "" {
		fn = fnName
	}
	perm := state.LambdaPermission{
		FunctionName: fn,
		StatementID:  logicalID,
		Action:       stringProp(props, "Action"),
		Principal:    stringProp(props, "Principal"),
		SourceArn:    stringProp(props, "SourceArn"),
	}
	if perm.Action == "" {
		perm.Action = "lambda:InvokeFunction"
	}
	if err := e.Lambda.PutPermission(ctx, perm); err != nil {
		return "", nil, err
	}
	return logicalID, nil, nil
}

func (e *Engine) createLambdaLayer(ctx context.Context, eval *EvalContext, props map[string]any) (string, map[string]string, error) {
	layerName := stringProp(props, "LayerName")
	if layerName == "" {
		return "", nil, fmt.Errorf("LayerName required")
	}
	zipBytes, err := layerZipFromProps(eval, props, e.S3)
	if err != nil {
		return "", nil, err
	}
	var runtimes []string
	if arr, ok := props["CompatibleRuntimes"].([]any); ok {
		for _, r := range arr {
			runtimes = append(runtimes, fmt.Sprint(r))
		}
	}
	layer := state.LambdaLayerVersion{
		LayerName:          layerName,
		CompatibleRuntimes: runtimes,
		Description:        stringProp(props, "Description"),
	}
	published, err := e.Lambda.PublishLayerVersion(ctx, layer, zipBytes)
	if err != nil {
		return "", nil, err
	}
	arn := fmt.Sprintf("arn:aws:lambda:%s:%s:layer:%s:%d", e.Region, e.AccountID, layerName, published.Version)
	_ = e.Lambda.SetLayerVersionArn(ctx, layerName, published.Version, arn)
	return arn, map[string]string{"Arn": arn}, nil
}

func (e *Engine) createLambdaVersion(ctx context.Context, props map[string]any) (string, map[string]string, error) {
	fnName := stringProp(props, "FunctionName")
	fn := lambdaNameFromARN(fnName)
	if fn == "" {
		fn = fnName
	}
	if fn == "" {
		return "", nil, fmt.Errorf("FunctionName is required for AWS::Lambda::Version")
	}
	ver, err := e.Lambda.PublishFunctionVersion(ctx, fn, stringProp(props, "Description"))
	if err != nil {
		return "", nil, err
	}
	return ver.VersionArn, map[string]string{"Arn": ver.VersionArn}, nil
}

func (e *Engine) createLambdaUrl(ctx context.Context, props map[string]any) (string, map[string]string, error) {
	target := stringProp(props, "TargetFunctionArn")
	fn := lambdaNameFromARN(target)
	if fn == "" {
		fn = target
	}
	if fn == "" {
		return "", nil, fmt.Errorf("TargetFunctionArn is required for AWS::Lambda::Url")
	}
	if _, err := e.Lambda.GetFunction(ctx, fn); err != nil {
		if errors.Is(err, state.ErrFunctionNotFound) {
			return "", nil, fmt.Errorf("function not found for AWS::Lambda::Url: %s", fn)
		}
		return "", nil, err
	}

	authType := strings.ToUpper(strings.TrimSpace(stringProp(props, "AuthType")))
	if authType == "" {
		authType = "NONE"
	}
	switch authType {
	case "NONE", "AWS_IAM":
	default:
		return "", nil, fmt.Errorf("unsupported AuthType for AWS::Lambda::Url: %s", authType)
	}

	if existing, err := e.Lambda.GetFunctionURL(ctx, fn); err == nil {
		fnRec, _ := e.Lambda.GetFunction(ctx, fn)
		return existing.URLID, map[string]string{
			"FunctionArn": fnRec.FunctionArn,
		}, nil
	} else if !errors.Is(err, state.ErrFunctionURLNotFound) {
		return "", nil, err
	}

	urlID, err := newCFNLambdaURLID()
	if err != nil {
		return "", nil, err
	}
	url := state.LambdaFunctionURL{
		FunctionName: fn,
		URLID:        urlID,
		AuthType:     authType,
		CreatedAt:    time.Now().UTC(),
	}
	if err := e.Lambda.CreateFunctionURL(ctx, url); err != nil {
		if errors.Is(err, state.ErrFunctionURLExists) {
			existing, gErr := e.Lambda.GetFunctionURL(ctx, fn)
			if gErr != nil {
				return "", nil, gErr
			}
			fnRec, _ := e.Lambda.GetFunction(ctx, fn)
			return existing.URLID, map[string]string{"FunctionArn": fnRec.FunctionArn}, nil
		}
		return "", nil, err
	}
	fnRec, err := e.Lambda.GetFunction(ctx, fn)
	if err != nil {
		return "", nil, err
	}
	return urlID, map[string]string{"FunctionArn": fnRec.FunctionArn}, nil
}

func newCFNLambdaURLID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", buf), nil
}

func (e *Engine) createRestAPI(ctx context.Context, logicalID string, props map[string]any) (string, map[string]string, error) {
	name := stringProp(props, "Name")
	if name == "" {
		return "", nil, fmt.Errorf("Name required")
	}
	id, err := newAPIGatewayID()
	if err != nil {
		return "", nil, err
	}
	api := state.RestAPI{
		ID:          id,
		Name:        name,
		Description: stringProp(props, "Description"),
		CreatedAt:   time.Now().UTC(),
	}
	if err := e.APIGW.CreateRestAPI(ctx, api); err != nil {
		return "", nil, err
	}
	created, err := e.APIGW.GetRestAPI(ctx, id)
	if err != nil {
		return "", nil, err
	}
	_ = logicalID
	attrs := map[string]string{"RootResourceId": created.RootResourceID}
	return id, attrs, nil
}

func (e *Engine) createAPIGWResource(ctx context.Context, props map[string]any) (string, map[string]string, error) {
	restAPIID := stringProp(props, "RestApiId")
	parentID := stringProp(props, "ParentId")
	pathPart := stringProp(props, "PathPart")
	if restAPIID == "" || parentID == "" || pathPart == "" {
		return "", nil, fmt.Errorf("RestApiId, ParentId, PathPart required")
	}
	id, err := newAPIGatewayID()
	if err != nil {
		return "", nil, err
	}
	res := state.APIGatewayResource{
		ID:        id,
		RestAPIID: restAPIID,
		ParentID:  parentID,
		PathPart:  pathPart,
	}
	if err := e.APIGW.CreateResource(ctx, res); err != nil {
		return "", nil, err
	}
	created, err := e.APIGW.GetResource(ctx, restAPIID, id)
	if err != nil {
		return "", nil, err
	}
	return created.ID, nil, nil
}

func (e *Engine) createAPIGWMethod(ctx context.Context, logicalID string, props map[string]any) (string, map[string]string, error) {
	restAPIID := stringProp(props, "RestApiId")
	resourceID := stringProp(props, "ResourceId")
	httpMethod := strings.ToUpper(stringProp(props, "HttpMethod"))
	if restAPIID == "" || resourceID == "" || httpMethod == "" {
		return "", nil, fmt.Errorf("RestApiId, ResourceId, HttpMethod required")
	}
	method := state.APIGatewayMethod{
		RestAPIID:         restAPIID,
		ResourceID:        resourceID,
		HTTPMethod:        httpMethod,
		AuthorizationType: stringProp(props, "AuthorizationType"),
		AuthorizerID:      stringProp(props, "AuthorizerId"),
	}
	if method.AuthorizationType == "" {
		method.AuthorizationType = "NONE"
	}
	if err := e.APIGW.PutMethod(ctx, method); err != nil {
		return "", nil, err
	}
	if integration, ok := props["Integration"].(map[string]any); ok {
		integ := state.APIGatewayIntegration{
			RestAPIID:             restAPIID,
			ResourceID:            resourceID,
			HTTPMethod:            httpMethod,
			Type:                  stringProp(integration, "Type"),
			IntegrationHTTPMethod: strings.ToUpper(stringProp(integration, "IntegrationHttpMethod")),
			URI:                   stringProp(integration, "Uri"),
		}
		if integ.Type == "" {
			integ.Type = "AWS_PROXY"
		}
		if err := e.APIGW.PutIntegration(ctx, integ); err != nil {
			return "", nil, err
		}
	}
	physical := fmt.Sprintf("%s|%s|%s", restAPIID, resourceID, httpMethod)
	_ = logicalID
	return physical, nil, nil
}

func (e *Engine) createAPIGWAuthorizer(ctx context.Context, props map[string]any) (string, map[string]string, error) {
	restAPIID := stringProp(props, "RestApiId")
	name := stringProp(props, "Name")
	authorizerURI := stringProp(props, "AuthorizerUri")
	if restAPIID == "" {
		return "", nil, fmt.Errorf("RestApiId is required for AWS::ApiGateway::Authorizer")
	}
	if name == "" {
		return "", nil, fmt.Errorf("Name is required for AWS::ApiGateway::Authorizer")
	}
	if authorizerURI == "" {
		return "", nil, fmt.Errorf("AuthorizerUri is required for AWS::ApiGateway::Authorizer")
	}
	authorizerType := strings.ToUpper(stringProp(props, "Type"))
	if authorizerType == "" {
		authorizerType = strings.ToUpper(stringProp(props, "AuthType"))
	}
	if authorizerType == "" {
		authorizerType = "REQUEST"
	}
	id, err := newAPIGatewayID()
	if err != nil {
		return "", nil, err
	}
	authorizer := state.APIGatewayAuthorizer{
		ID:                           id,
		RestAPIID:                    restAPIID,
		Name:                         name,
		Type:                         authorizerType,
		AuthorizerURI:                authorizerURI,
		IdentitySource:               stringProp(props, "IdentitySource"),
		AuthorizerResultTTLInSeconds: intProp(props, "AuthorizerResultTtlInSeconds", 300),
	}
	if err := e.APIGW.CreateAuthorizer(ctx, authorizer); err != nil {
		return "", nil, err
	}
	return id, nil, nil
}

func (e *Engine) createAPIGWDeployment(ctx context.Context, props map[string]any) (string, map[string]string, error) {
	restAPIID := stringProp(props, "RestApiId")
	if restAPIID == "" {
		return "", nil, fmt.Errorf("RestApiId required")
	}
	id, err := newAPIGatewayID()
	if err != nil {
		return "", nil, err
	}
	dep := state.APIGatewayDeployment{
		ID:          id,
		RestAPIID:   restAPIID,
		Description: stringProp(props, "Description"),
		CreatedAt:   time.Now().UTC(),
	}
	if err := e.APIGW.CreateDeployment(ctx, dep); err != nil {
		return "", nil, err
	}
	if stageName := stringProp(props, "StageName"); stageName != "" {
		stage := state.APIGatewayStage{
			RestAPIID:    restAPIID,
			StageName:    stageName,
			DeploymentID: id,
			CreatedAt:    time.Now().UTC(),
		}
		if err := e.APIGW.CreateStage(ctx, stage); err != nil {
			return "", nil, err
		}
	}
	return id, nil, nil
}

func (e *Engine) createAPIGWStage(ctx context.Context, props map[string]any) (string, map[string]string, error) {
	restAPIID := stringProp(props, "RestApiId")
	stageName := stringProp(props, "StageName")
	deploymentID := stringProp(props, "DeploymentId")
	if restAPIID == "" || stageName == "" || deploymentID == "" {
		return "", nil, fmt.Errorf("RestApiId, StageName, DeploymentId required")
	}
	stage := state.APIGatewayStage{
		RestAPIID:    restAPIID,
		StageName:    stageName,
		DeploymentID: deploymentID,
		CreatedAt:    time.Now().UTC(),
	}
	if err := e.APIGW.CreateStage(ctx, stage); err != nil {
		return "", nil, err
	}
	return stageName, nil, nil
}

func (e *Engine) createS3Bucket(ctx context.Context, eval *EvalContext, logicalID string, props map[string]any) (string, map[string]string, error) {
	if e.S3 == nil {
		return "", nil, fmt.Errorf("S3 store required for AWS::S3::Bucket")
	}
	name := stringProp(props, "BucketName")
	if name == "" {
		if reuse := eval.Physical[logicalID]; reuse != "" {
			name = reuse
		} else {
			suffix, err := newStackID()
			if err != nil {
				return "", nil, err
			}
			name = fmt.Sprintf("%s-%s", strings.ToLower(logicalID), strings.ToLower(suffix))
		}
	}
	if _, err := e.S3.CreateBucket(ctx, name); err != nil {
		return "", nil, err
	}
	if pab, ok := props["PublicAccessBlockConfiguration"].(map[string]any); ok {
		cfg := state.S3PublicAccessBlockConfiguration{
			BlockPublicAcls:       boolProp(pab, "BlockPublicAcls"),
			IgnorePublicAcls:      boolProp(pab, "IgnorePublicAcls"),
			BlockPublicPolicy:     boolProp(pab, "BlockPublicPolicy"),
			RestrictPublicBuckets: boolProp(pab, "RestrictPublicBuckets"),
		}
		_ = e.S3.PutPublicAccessBlock(ctx, name, cfg)
	}
	if tags, ok := props["Tags"].([]any); ok && len(tags) > 0 {
		var stored []state.S3BucketTag
		for _, item := range tags {
			tm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			key := stringProp(tm, "Key")
			if key == "" {
				continue
			}
			stored = append(stored, state.S3BucketTag{Key: key, Value: stringProp(tm, "Value")})
		}
		if len(stored) > 0 {
			_ = e.S3.PutBucketTagging(ctx, name, stored)
		}
	}
	arn := s3BucketARN(name)
	return name, map[string]string{
		"Arn":                arn,
		"DomainName":         s3BucketDomainName(name),
		"RegionalDomainName": s3BucketRegionalDomainName(name, e.Region),
	}, nil
}

func (e *Engine) createS3BucketPolicy(ctx context.Context, props map[string]any) (string, map[string]string, error) {
	if e.S3 == nil {
		return "", nil, fmt.Errorf("S3 store required for AWS::S3::BucketPolicy")
	}
	bucket := stringProp(props, "Bucket")
	if bucket == "" {
		return "", nil, fmt.Errorf("Bucket is required for AWS::S3::BucketPolicy")
	}
	doc, ok := props["PolicyDocument"]
	if !ok || doc == nil {
		return "", nil, fmt.Errorf("PolicyDocument is required for AWS::S3::BucketPolicy")
	}
	policyJSON, err := json.Marshal(doc)
	if err != nil {
		return "", nil, fmt.Errorf("PolicyDocument: %w", err)
	}
	if err := e.S3.PutBucketPolicy(ctx, bucket, string(policyJSON)); err != nil {
		return "", nil, err
	}
	return bucket, nil, nil
}

func (e *Engine) emptyS3Bucket(ctx context.Context, name string) error {
	if e.S3 == nil {
		return fmt.Errorf("S3 store required")
	}
	token := ""
	for {
		page, err := e.S3.ListObjectsV2(ctx, name, "", 1000, token)
		if err != nil {
			return err
		}
		if len(page.Objects) == 0 {
			return nil
		}
		objs := make([]state.S3DeleteObject, len(page.Objects))
		for i, obj := range page.Objects {
			objs[i] = state.S3DeleteObject{Key: obj.Key}
		}
		if _, err := e.S3.DeleteObjects(ctx, name, objs); err != nil {
			return err
		}
		if page.NextContinuationToken == "" {
			return nil
		}
		token = page.NextContinuationToken
	}
}

func (e *Engine) createLogsLogGroup(ctx context.Context, props map[string]any) (string, map[string]string, error) {
	name := stringProp(props, "LogGroupName")
	if name == "" {
		return "", nil, fmt.Errorf("LogGroupName is required for AWS::Logs::LogGroup")
	}
	arn := fmt.Sprintf("arn:aws:logs:%s:%s:log-group:%s:*", e.Region, e.AccountID, name)
	if e.Logs == nil {
		return name, map[string]string{"Arn": arn}, nil
	}
	group := state.StoredCloudWatchLogGroup{
		Name:         name,
		ARN:          arn,
		CreationTime: time.Now().UTC().UnixMilli(),
	}
	if days := intProp(props, "RetentionInDays", 0); days > 0 {
		group.RetentionInDays = &days
	}
	if err := e.Logs.PutLogGroup(ctx, group); err != nil {
		if errors.Is(err, state.ErrCloudWatchLogGroupExists) {
			return name, map[string]string{"Arn": arn}, nil
		}
		return "", nil, err
	}
	return name, map[string]string{"Arn": arn}, nil
}

func (e *Engine) createAPIGWGatewayResponse(_ context.Context, props map[string]any) (string, map[string]string, error) {
	responseType := stringProp(props, "ResponseType")
	if responseType == "" {
		return "", nil, fmt.Errorf("ResponseType is required for AWS::ApiGateway::GatewayResponse")
	}
	restAPIID := stringProp(props, "RestApiId")
	if restAPIID == "" {
		return "", nil, fmt.Errorf("RestApiId is required for AWS::ApiGateway::GatewayResponse")
	}
	physicalID := fmt.Sprintf("%s:%s", restAPIID, responseType)
	return physicalID, nil, nil
}

func (e *Engine) createEventsRule(ctx context.Context, logicalID string, props map[string]any) (string, map[string]string, error) {
	name := stringProp(props, "Name")
	if name == "" {
		name = logicalID
	}
	rule := state.StoredEventBridgeRule{
		Name:               name,
		ARN:                fmt.Sprintf("arn:aws:events:%s:%s:rule/%s", e.Region, e.AccountID, name),
		ScheduleExpression: stringProp(props, "ScheduleExpression"),
		EventPattern:       stringProp(props, "EventPattern"),
		State:              stringProp(props, "State"),
		Description:        stringProp(props, "Description"),
		EventBusName:       "default",
		CreatedAt:          time.Now().UTC().Format(time.RFC3339),
	}
	if rule.State == "" {
		rule.State = "ENABLED"
	}
	if err := e.Events.PutRule(ctx, rule); err != nil {
		return "", nil, err
	}
	if targets, ok := props["Targets"].([]any); ok && len(targets) > 0 {
		var stored []state.StoredEventBridgeTarget
		for i, item := range targets {
			tm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			id := stringProp(tm, "Id")
			if id == "" {
				id = fmt.Sprintf("target-%d", i)
			}
			stored = append(stored, state.StoredEventBridgeTarget{
				EventBusName: state.DefaultEventBridgeBusName,
				RuleName:     name,
				TargetID:     id,
				ARN:          stringProp(tm, "Arn"),
				InputJSON:    stringProp(tm, "Input"),
			})
		}
		if len(stored) > 0 {
			_ = e.Events.PutTargets(ctx, state.DefaultEventBridgeBusName, name, stored)
		}
	}
	return rule.ARN, map[string]string{"Arn": rule.ARN}, nil
}

func generatedPhysicalName(logicalID string) string {
	name := logicalID
	if name == "" {
		return "resource"
	}
	if len(name) > 64 {
		return name[:64]
	}
	return name
}

func stringListProp(m map[string]any, key string) []string {
	if m == nil {
		return nil
	}
	raw, ok := m[key]
	if !ok || raw == nil {
		return nil
	}
	switch t := raw.(type) {
	case []any:
		var out []string
		for _, item := range t {
			if isAbsent(item) {
				continue
			}
			s := strings.TrimSpace(fmt.Sprint(item))
			if s == "" {
				continue
			}
			out = append(out, s)
		}
		return out
	case string:
		if strings.TrimSpace(t) == "" {
			return nil
		}
		return []string{t}
	default:
		return nil
	}
}

func stringProp(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

func propJSONString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

func intProp(m map[string]any, key string, def int) int {
	s := stringProp(m, key)
	if s == "" {
		return def
	}
	var n int
	fmt.Sscanf(s, "%d", &n)
	if n <= 0 {
		return def
	}
	return n
}

func boolProp(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	v, ok := m[key]
	if !ok || v == nil {
		return false
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return strings.EqualFold(fmt.Sprint(v), "true")
}

func iamRoleNameFromARN(arn string) string {
	const marker = ":role/"
	i := strings.LastIndex(arn, marker)
	if i < 0 {
		return arn
	}
	return arn[i+len(marker):]
}

func lambdaNameFromARN(arn string) string {
	const marker = ":function:"
	i := strings.Index(arn, marker)
	if i < 0 {
		return arn
	}
	rest := arn[i+len(marker):]
	if j := strings.Index(rest, ":"); j >= 0 {
		return rest[:j]
	}
	return rest
}

func parseLayerARN(arn string) (string, int, bool) {
	const marker = ":layer:"
	i := strings.Index(arn, marker)
	if i < 0 {
		return "", 0, false
	}
	rest := arn[i+len(marker):]
	parts := strings.Split(rest, ":")
	if len(parts) != 2 {
		return "", 0, false
	}
	var ver int
	fmt.Sscanf(parts[1], "%d", &ver)
	return parts[0], ver, ver > 0
}

func parseFunctionVersionARN(arn string) (string, int, bool) {
	const marker = ":function:"
	i := strings.Index(arn, marker)
	if i < 0 {
		return "", 0, false
	}
	rest := arn[i+len(marker):]
	parts := strings.Split(rest, ":")
	if len(parts) != 2 {
		return "", 0, false
	}
	var ver int
	fmt.Sscanf(parts[1], "%d", &ver)
	return parts[0], ver, ver > 0
}

func lambdaZipFromProps(eval *EvalContext, props map[string]any, s3 state.S3Store) ([]byte, error) {
	code, ok := props["Code"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("Lambda missing Code")
	}
	return zipFromArtifactMap(eval, code, "Code", s3)
}

func layerZipFromProps(eval *EvalContext, props map[string]any, s3 state.S3Store) ([]byte, error) {
	content, ok := props["Content"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("LayerVersion missing Content")
	}
	return zipFromArtifactMap(eval, content, "Content", s3)
}

func zipFromArtifactMap(eval *EvalContext, artifact map[string]any, label string, s3 state.S3Store) ([]byte, error) {
	if z := stringProp(artifact, "ZipFile"); z != "" {
		return base64.StdEncoding.DecodeString(z)
	}
	bucket := stringProp(artifact, "S3Bucket")
	key := stringProp(artifact, "S3Key")
	if bucket == "" || key == "" {
		return nil, fmt.Errorf("%s requires ZipFile or S3Bucket+S3Key", label)
	}
	if s3 == nil {
		return nil, fmt.Errorf("S3 store required for %s.S3Bucket", label)
	}
	_, body, err := s3.GetObject(eval.Ctx, bucket, key)
	return body, err
}

func writeLambdaFunctionCode(store state.LambdaStore, functionName string, zipBytes []byte) error {
	if err := store.EnsureLambdaLayout(context.Background()); err != nil {
		return err
	}
	zipDir := filepath.Join(store.LambdaDataDir(), functionName)
	if err := os.MkdirAll(zipDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(zipDir, "code.zip"), zipBytes, 0o644)
}

func newAPIGatewayID() (string, error) {
	buf := make([]byte, 10)
	max := big.NewInt(int64(len(apigwIDChars)))
	for i := range buf {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		buf[i] = apigwIDChars[n.Int64()]
	}
	return string(buf), nil
}

const apigwIDChars = "0123456789abcdefghijklmnopqrstuvwxyz"
