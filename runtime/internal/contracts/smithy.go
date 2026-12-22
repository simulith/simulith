package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

type smithyAST struct {
	Shapes map[string]smithyShape `json:"shapes"`
}

type smithyShape struct {
	Type     string                    `json:"type"`
	Version  string                    `json:"version"`
	Input    *smithyRef                `json:"input"`
	Output   *smithyRef                `json:"output"`
	Operations []smithyRef             `json:"operations"`
	Traits   map[string]json.RawMessage `json:"traits"`
}

type smithyRef struct {
	Target string `json:"target"`
}

type awsServiceTrait struct {
	EndpointPrefix string `json:"endpointPrefix"`
	SDKID          string `json:"sdkId"`
}

func parseSmithyModel(data []byte) ([]Operation, error) {
	var ast smithyAST
	if err := json.Unmarshal(data, &ast); err != nil {
		return nil, fmt.Errorf("decode smithy ast: %w", err)
	}

	var ops []Operation
	for shapeID, shape := range ast.Shapes {
		if shape.Type != "service" {
			continue
		}

		protocol, ok := serviceJSONProtocol(shape.Traits)
		if !ok {
			continue
		}

		serviceKey := shapeIDSuffix(shapeID)
		endpointPrefix := serviceEndpointPrefix(shape.Traits)

		for _, opRef := range shape.Operations {
			opShape, exists := ast.Shapes[opRef.Target]
			if !exists || opShape.Type != "operation" {
				continue
			}

			opName := shapeIDSuffix(opRef.Target)
			target := serviceKey + "." + opName

			outputShape := ""
			if opShape.Output != nil {
				outputShape = opShape.Output.Target
			}

			ops = append(ops, Operation{
				Target:         target,
				Name:           opName,
				ServiceID:      serviceKey,
				EndpointPrefix: endpointPrefix,
				Protocol:       protocol,
				OutputShape:    outputShape,
			})
		}
	}

	return ops, nil
}

func serviceJSONProtocol(traits map[string]json.RawMessage) (JSONProtocol, bool) {
	if traits == nil {
		return JSONProtocolUnknown, false
	}
	if _, ok := traits["aws.protocols#awsJson1_0"]; ok {
		return JSONProtocol10, true
	}
	if _, ok := traits["aws.protocols#awsJson1_1"]; ok {
		return JSONProtocol11, true
	}
	return JSONProtocolUnknown, false
}

func serviceEndpointPrefix(traits map[string]json.RawMessage) string {
	if traits == nil {
		return ""
	}
	raw, ok := traits["aws.api#service"]
	if !ok {
		return ""
	}
	var svc awsServiceTrait
	if err := json.Unmarshal(raw, &svc); err != nil {
		return ""
	}
	return svc.EndpointPrefix
}

func shapeIDSuffix(shapeID string) string {
	if i := strings.LastIndex(shapeID, "#"); i >= 0 {
		return shapeID[i+1:]
	}
	return shapeID
}
