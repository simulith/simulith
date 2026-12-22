package lambda

import (
	"encoding/json"

	"github.com/simulith/simulith/runtime/internal/state"
)

type vpcConfigRequest struct {
	SubnetIds         []string `json:"SubnetIds"`
	SecurityGroupIds  []string `json:"SecurityGroupIds"`
}

type vpcConfigResponse struct {
	SubnetIds         []string `json:"SubnetIds"`
	SecurityGroupIds  []string `json:"SecurityGroupIds"`
	IPv6AllowedForDualStack bool `json:"Ipv6AllowedForDualStack,omitempty"`
}

func vpcConfigFromRequest(req *vpcConfigRequest) *state.LambdaVpcConfig {
	if req == nil {
		return nil
	}
	if len(req.SubnetIds) == 0 && len(req.SecurityGroupIds) == 0 {
		return nil
	}
	return &state.LambdaVpcConfig{
		SubnetIds:        append([]string(nil), req.SubnetIds...),
		SecurityGroupIds: append([]string(nil), req.SecurityGroupIds...),
	}
}

func parseVpcConfigRequest(raw json.RawMessage) (*state.LambdaVpcConfig, error) {
	if string(raw) == "null" {
		return nil, nil
	}
	var req vpcConfigRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, err
	}
	if len(req.SubnetIds) == 0 && len(req.SecurityGroupIds) == 0 {
		return nil, nil
	}
	return &state.LambdaVpcConfig{
		SubnetIds:        append([]string(nil), req.SubnetIds...),
		SecurityGroupIds: append([]string(nil), req.SecurityGroupIds...),
	}, nil
}

func toVpcConfigResponse(cfg *state.LambdaVpcConfig) *vpcConfigResponse {
	if cfg == nil || (len(cfg.SubnetIds) == 0 && len(cfg.SecurityGroupIds) == 0) {
		return nil
	}
	return &vpcConfigResponse{
		SubnetIds:        append([]string(nil), cfg.SubnetIds...),
		SecurityGroupIds: append([]string(nil), cfg.SecurityGroupIds...),
	}
}

func cloneVpcConfig(cfg *state.LambdaVpcConfig) *state.LambdaVpcConfig {
	if cfg == nil {
		return nil
	}
	return &state.LambdaVpcConfig{
		SubnetIds:        append([]string(nil), cfg.SubnetIds...),
		SecurityGroupIds: append([]string(nil), cfg.SecurityGroupIds...),
	}
}
