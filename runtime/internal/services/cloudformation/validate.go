package cloudformation

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
)

var supportedCFNResourceTypes = map[string]struct{}{
	"AWS::IAM::Role":                   {},
	"AWS::IAM::Policy":                 {},
	"AWS::Lambda::Function":            {},
	"AWS::Lambda::Permission":          {},
	"AWS::Lambda::LayerVersion":        {},
	"AWS::Lambda::Version":             {},
	"AWS::Lambda::Url":                 {},
	"AWS::ApiGateway::RestApi":         {},
	"AWS::ApiGateway::Resource":        {},
	"AWS::ApiGateway::Method":          {},
	"AWS::ApiGateway::Authorizer":      {},
	"AWS::ApiGateway::Deployment":      {},
	"AWS::ApiGateway::Stage":           {},
	"AWS::ApiGateway::GatewayResponse": {},
	"AWS::Events::Rule":                {},
	"AWS::S3::Bucket":                  {},
	"AWS::S3::BucketPolicy":            {},
	"AWS::Logs::LogGroup":              {},
	"AWS::DynamoDB::Table":             {},
	"AWS::EC2::LaunchTemplate":          {},
	"AWS::EC2::Instance":                {},
	"AWS::AutoScaling::AutoScalingGroup": {},
	"AWS::CloudFormation::Stack":       {},
}

func isSupportedResourceType(resType string) bool {
	_, ok := supportedCFNResourceTypes[resType]
	return ok
}

func validateTemplateDocument(tmpl *Template) error {
	if tmpl == nil {
		return fmt.Errorf("invalid template")
	}
	if _, err := SortResources(tmpl); err != nil {
		return err
	}
	for name, def := range tmpl.Resources {
		if !isSupportedResourceType(def.Type) && !isPermissiveNoOpType(def.Type) && !isCustomResourceType(def.Type) {
			return fmt.Errorf("unsupported resource type %s in resource %q", def.Type, name)
		}
	}
	return nil
}

func templateCapabilities(tmpl *Template) (caps []string, reason string) {
	if tmpl == nil {
		return nil, ""
	}
	hasIAM := false
	hasNamed := false
	var namedTypes []string
	for _, def := range tmpl.Resources {
		switch def.Type {
		case "AWS::IAM::Role":
			hasIAM = true
			if roleName, ok := def.Properties["RoleName"].(string); ok && strings.TrimSpace(roleName) != "" {
				hasNamed = true
				namedTypes = append(namedTypes, def.Type)
			}
		case "AWS::IAM::Policy":
			hasIAM = true
			if policyName, ok := def.Properties["PolicyName"].(string); ok && strings.TrimSpace(policyName) != "" {
				hasNamed = true
				namedTypes = append(namedTypes, def.Type)
			}
		}
	}
	// AWS returns CAPABILITY_NAMED_IAM alone when any IAM resource sets a name.
	// That capability covers CAPABILITY_IAM.
	if hasNamed {
		caps = append(caps, "CAPABILITY_NAMED_IAM")
	} else if hasIAM {
		caps = append(caps, "CAPABILITY_IAM")
	}
	if len(caps) == 0 {
		return caps, ""
	}
	if len(namedTypes) == 0 {
		namedTypes = []string{"AWS::IAM::Role"}
	}
	sort.Strings(namedTypes)
	uniq := namedTypes[:0]
	var prev string
	for _, t := range namedTypes {
		if t == prev {
			continue
		}
		uniq = append(uniq, t)
		prev = t
	}
	reason = "The following resource(s) require capabilities: [" + strings.Join(uniq, ", ") + "]"
	return caps, reason
}

func (h *Handler) validateTemplate(w http.ResponseWriter, values url.Values) {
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
	tmpl, err := ParseTemplate(templateBody)
	if err != nil {
		writeCFNFault(w, "ValidationError", err.Error())
		return
	}
	if err := validateTemplateDocument(tmpl); err != nil {
		writeCFNFault(w, "ValidationError", err.Error())
		return
	}
	caps, capReason := templateCapabilities(tmpl)
	params := make([]queryresp.CFNValidateParameter, len(tmpl.Parameters))
	for i, p := range tmpl.Parameters {
		params[i] = queryresp.CFNValidateParameter{
			Key:         p.Key,
			Default:     p.Default,
			Description: p.Description,
			NoEcho:      p.NoEcho,
		}
	}
	queryresp.WriteCFNValidateTemplate(w, tmpl.Description, params, caps, capReason)
}
