package contracts

import (
	"encoding/json"
	"fmt"
)

func parseSmithyQueryModel(data []byte) ([]QueryOperation, string, error) {
	var ast smithyAST
	if err := json.Unmarshal(data, &ast); err != nil {
		return nil, "", fmt.Errorf("decode smithy ast: %w", err)
	}

	var ops []QueryOperation
	apiVersion := ""

	for shapeID, shape := range ast.Shapes {
		if shape.Type != "service" {
			continue
		}
		if !serviceQueryCompatible(shape.Traits) {
			continue
		}

		serviceKey := shapeIDSuffix(shapeID)
		endpointPrefix := serviceEndpointPrefix(shape.Traits)
		if shape.Version != "" {
			apiVersion = shape.Version
		}

		for _, opRef := range shape.Operations {
			opShape, exists := ast.Shapes[opRef.Target]
			if !exists || opShape.Type != "operation" {
				continue
			}

			opName := shapeIDSuffix(opRef.Target)
			outputShape := ""
			if opShape.Output != nil {
				outputShape = opShape.Output.Target
			}

			ops = append(ops, QueryOperation{
				Name:           opName,
				ServiceID:      serviceKey,
				EndpointPrefix: endpointPrefix,
				OutputShape:    outputShape,
			})
		}
	}

	if apiVersion == "" {
		apiVersion = SQSAPIVersion
	}
	return ops, apiVersion, nil
}

func serviceQueryCompatible(traits map[string]json.RawMessage) bool {
	if traits == nil {
		return false
	}
	if _, ok := traits["aws.protocols#awsQuery"]; ok {
		return true
	}
	if _, ok := traits["aws.protocols#awsQueryCompatible"]; ok {
		return true
	}
	return false
}
