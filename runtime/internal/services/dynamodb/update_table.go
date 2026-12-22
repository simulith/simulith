package dynamodb

import (
	"encoding/json"
	"fmt"
	"strings"
)

var updateTableUnsupportedFields = []string{
	"ReplicaUpdates",
	"MultiRegionConsistency",
	"GlobalTableWitnessUpdates",
	"GlobalTableSettingsReplicationMode",
}

func validateUpdateTableUnsupportedFields(body []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return fmt.Errorf("invalid UpdateTable request")
	}
	for _, field := range updateTableUnsupportedFields {
		val, ok := raw[field]
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(string(val))
		if trimmed == "" || trimmed == "null" || trimmed == "{}" || trimmed == "[]" {
			continue
		}
		return fmt.Errorf("%s is not supported", field)
	}
	return nil
}

func applyUpdateTable(desc TableDescription, input UpdateTableInput) (TableDescription, error) {
	if !hasUpdateTableChanges(input) {
		return TableDescription{}, fmt.Errorf("no updates specified")
	}

	out := desc
	out.TableStatus = tableStatusActive

	if billing := strings.TrimSpace(input.BillingMode); billing != "" {
		switch billing {
		case billingPayPerRequest:
			out.BillingModeSummary = map[string]string{"BillingMode": billingPayPerRequest}
			out.ProvisionedThroughput = nil
		case billingProvisioned:
			if input.ProvisionedThroughput == nil {
				return TableDescription{}, fmt.Errorf("ProvisionedThroughput is required when BillingMode is PROVISIONED")
			}
			out.BillingModeSummary = map[string]string{"BillingMode": billingProvisioned}
			out.ProvisionedThroughput = input.ProvisionedThroughput
		default:
			return TableDescription{}, fmt.Errorf("unsupported BillingMode %q", billing)
		}
	} else if input.ProvisionedThroughput != nil {
		if out.BillingModeSummary == nil || out.BillingModeSummary["BillingMode"] != billingProvisioned {
			return TableDescription{}, fmt.Errorf("ProvisionedThroughput update requires PROVISIONED billing mode")
		}
		out.ProvisionedThroughput = input.ProvisionedThroughput
	}

	if input.StreamSpecification != nil {
		if err := applyStreamUpdate(&out, input.StreamSpecification); err != nil {
			return TableDescription{}, err
		}
	}

	if input.SSESpecification != nil {
		if err := applySSEUpdate(&out, input.SSESpecification); err != nil {
			return TableDescription{}, err
		}
	}

	if input.DeletionProtectionEnabled != nil {
		enabled := *input.DeletionProtectionEnabled
		out.DeletionProtectionEnabled = &enabled
	}

	if tc := strings.TrimSpace(input.TableClass); tc != "" {
		out.TableClassSummary = &TableClassSummary{
			TableClass: tc,
		}
	}

	if len(input.AttributeDefinitions) > 0 {
		if err := mergeAttributeDefinitions(&out, input.AttributeDefinitions); err != nil {
			return TableDescription{}, err
		}
	}

	if len(input.GlobalSecondaryIndexUpdates) > 0 {
		if err := applyGlobalSecondaryIndexUpdates(&out, input.GlobalSecondaryIndexUpdates); err != nil {
			return TableDescription{}, err
		}
	}

	return normalizeTableDescriptionForResponse(out), nil
}

func hasUpdateTableChanges(input UpdateTableInput) bool {
	return strings.TrimSpace(input.BillingMode) != "" ||
		input.ProvisionedThroughput != nil ||
		input.StreamSpecification != nil ||
		input.SSESpecification != nil ||
		input.DeletionProtectionEnabled != nil ||
		strings.TrimSpace(input.TableClass) != "" ||
		input.OnDemandThroughput != nil ||
		input.WarmThroughput != nil ||
		len(input.AttributeDefinitions) > 0 ||
		len(input.GlobalSecondaryIndexUpdates) > 0
}

func streamEnabled(spec map[string]any) bool {
	if spec == nil {
		return false
	}
	raw, ok := spec["StreamEnabled"]
	if !ok {
		return false
	}
	switch v := raw.(type) {
	case bool:
		return v
	case json.Number:
		return v.String() == "true"
	default:
		return false
	}
}

func applyStreamUpdate(desc *TableDescription, spec *StreamSpecificationInput) error {
	current := streamEnabled(desc.StreamSpecification)
	if spec.StreamEnabled {
		if current {
			return fmt.Errorf("table already has an enabled stream")
		}
		vt := strings.TrimSpace(spec.StreamViewType)
		if !validStreamViewType(vt) {
			return fmt.Errorf("StreamViewType is required and must be KEYS_ONLY, NEW_IMAGE, OLD_IMAGE, or NEW_AND_OLD_IMAGES")
		}
		desc.StreamSpecification = map[string]any{
			"StreamEnabled":  true,
			"StreamViewType": vt,
		}
		return nil
	}
	if !current {
		return fmt.Errorf("table does not have an enabled stream")
	}
	desc.StreamSpecification = nil
	return nil
}

func applySSEUpdate(desc *TableDescription, spec *SSESpecification) error {
	if spec.Enabled == nil {
		return fmt.Errorf("SSESpecification.Enabled is required")
	}
	if *spec.Enabled {
		sseType := strings.TrimSpace(spec.SSEType)
		if sseType == "" {
			sseType = "KMS"
		}
		if sseType != "KMS" {
			return fmt.Errorf("unsupported SSEType %q", sseType)
		}
		desc.SSEDescription = &SSEDescription{
			Status:  "ENABLED",
			SSEType: sseType,
		}
		if key := strings.TrimSpace(spec.KMSMasterKeyId); key != "" {
			desc.SSEDescription.KMSMasterKeyArn = key
		}
		return nil
	}
	desc.SSEDescription = nil
	return nil
}

func mergeAttributeDefinitions(desc *TableDescription, defs []AttributeDefinition) error {
	byName := map[string]string{}
	for _, def := range desc.AttributeDefinitions {
		byName[def.AttributeName] = def.AttributeType
	}
	for _, def := range defs {
		name := strings.TrimSpace(def.AttributeName)
		if name == "" {
			return fmt.Errorf("AttributeDefinitions AttributeName is required")
		}
		switch def.AttributeType {
		case "S", "N", "B":
		default:
			return fmt.Errorf("unsupported AttributeType %q", def.AttributeType)
		}
		if existing, ok := byName[name]; ok && existing != def.AttributeType {
			return fmt.Errorf("AttributeDefinitions type mismatch for %q", name)
		}
		byName[name] = def.AttributeType
	}
	out := make([]AttributeDefinition, 0, len(byName))
	for name, typ := range byName {
		out = append(out, AttributeDefinition{AttributeName: name, AttributeType: typ})
	}
	desc.AttributeDefinitions = out
	return nil
}

func applyGlobalSecondaryIndexUpdates(desc *TableDescription, updates []GlobalSecondaryIndexUpdate) error {
	if len(updates) != 1 {
		return fmt.Errorf("only one GlobalSecondaryIndexUpdate is allowed per request")
	}
	update := updates[0]
	actions := 0
	if update.Create != nil {
		actions++
	}
	if update.Update != nil {
		actions++
	}
	if update.Delete != nil {
		actions++
	}
	if actions != 1 {
		return fmt.Errorf("GlobalSecondaryIndexUpdate must specify exactly one of Create, Update, or Delete")
	}

	switch {
	case update.Create != nil:
		return createGlobalSecondaryIndex(desc, *update.Create)
	case update.Update != nil:
		return updateGlobalSecondaryIndex(desc, *update.Update)
	case update.Delete != nil:
		return deleteGlobalSecondaryIndex(desc, *update.Delete)
	default:
		return fmt.Errorf("invalid GlobalSecondaryIndexUpdate")
	}
}

func createGlobalSecondaryIndex(desc *TableDescription, action CreateGlobalSecondaryIndexAction) error {
	name := strings.TrimSpace(action.IndexName)
	if name == "" {
		return fmt.Errorf("IndexName is required")
	}
	for _, gsi := range desc.GlobalSecondaryIndexes {
		if gsi.IndexName == name {
			return fmt.Errorf("global secondary index %q already exists", name)
		}
	}
	if len(action.KeySchema) == 0 {
		return fmt.Errorf("KeySchema is required")
	}
	hashAttr, rangeAttr, err := partitionAndSortAttrs(action.KeySchema)
	if err != nil {
		return err
	}
	_ = rangeAttr
	defined := map[string]struct{}{}
	for _, def := range desc.AttributeDefinitions {
		defined[def.AttributeName] = struct{}{}
	}
	if _, ok := defined[hashAttr]; !ok {
		return fmt.Errorf("AttributeDefinitions must include key attribute %q", hashAttr)
	}
	if rangeAttr != "" {
		if _, ok := defined[rangeAttr]; !ok {
			return fmt.Errorf("AttributeDefinitions must include key attribute %q", rangeAttr)
		}
	}
	billing := billingPayPerRequest
	if desc.BillingModeSummary != nil {
		billing = desc.BillingModeSummary["BillingMode"]
	}
	if billing == billingProvisioned && action.ProvisionedThroughput == nil {
		return fmt.Errorf("ProvisionedThroughput is required for GSI on PROVISIONED table")
	}
	gsi := GlobalSecondaryIndex{
		IndexName:   name,
		KeySchema:   action.KeySchema,
		Projection:  action.Projection,
		IndexStatus: tableStatusActive,
	}
	if billing == billingProvisioned {
		gsi.ProvisionedThroughput = action.ProvisionedThroughput
	}
	desc.GlobalSecondaryIndexes = append(desc.GlobalSecondaryIndexes, gsi)
	return nil
}

func updateGlobalSecondaryIndex(desc *TableDescription, action UpdateGlobalSecondaryIndexAction) error {
	name := strings.TrimSpace(action.IndexName)
	if name == "" {
		return fmt.Errorf("IndexName is required")
	}
	billing := billingPayPerRequest
	if desc.BillingModeSummary != nil {
		billing = desc.BillingModeSummary["BillingMode"]
	}
	if action.ProvisionedThroughput == nil {
		if billing == billingPayPerRequest {
			return nil
		}
		return fmt.Errorf("ProvisionedThroughput is required")
	}
	for i, gsi := range desc.GlobalSecondaryIndexes {
		if gsi.IndexName != name {
			continue
		}
		if billing == billingPayPerRequest {
			// No-op throughput update on on-demand tables.
			return nil
		}
		desc.GlobalSecondaryIndexes[i].ProvisionedThroughput = action.ProvisionedThroughput
		return nil
	}
	return fmt.Errorf("global secondary index %q not found", name)
}

func deleteGlobalSecondaryIndex(desc *TableDescription, action DeleteGlobalSecondaryIndexAction) error {
	name := strings.TrimSpace(action.IndexName)
	if name == "" {
		return fmt.Errorf("IndexName is required")
	}
	for i, gsi := range desc.GlobalSecondaryIndexes {
		if gsi.IndexName != name {
			continue
		}
		desc.GlobalSecondaryIndexes = append(desc.GlobalSecondaryIndexes[:i], desc.GlobalSecondaryIndexes[i+1:]...)
		return nil
	}
	return fmt.Errorf("global secondary index %q not found", name)
}

func tableDeletionProtectionEnabled(desc TableDescription) bool {
	return desc.DeletionProtectionEnabled != nil && *desc.DeletionProtectionEnabled
}
