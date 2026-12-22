package dynamodb

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	tableStatusActive    = "ACTIVE"
	billingPayPerRequest = "PAY_PER_REQUEST"
	billingProvisioned   = "PROVISIONED"
)

// effectiveBillingMode matches AWS CreateTable: omitting BillingMode with
// ProvisionedThroughput implies PROVISIONED (boto3, PynamoDB, Terraform).
func effectiveBillingMode(input CreateTableInput) string {
	billing := strings.TrimSpace(input.BillingMode)
	if billing != "" {
		return billing
	}
	if input.ProvisionedThroughput != nil {
		return billingProvisioned
	}
	return billingPayPerRequest
}

// KeySchemaElement is a DynamoDB key schema entry.
type KeySchemaElement struct {
	AttributeName string `json:"AttributeName"`
	KeyType       string `json:"KeyType"`
}

// AttributeDefinition describes a key attribute type.
type AttributeDefinition struct {
	AttributeName string `json:"AttributeName"`
	AttributeType string `json:"AttributeType"`
}

// ProvisionedThroughput holds RCU/WCU settings.
type ProvisionedThroughput struct {
	ReadCapacityUnits  int64 `json:"ReadCapacityUnits"`
	WriteCapacityUnits int64 `json:"WriteCapacityUnits"`
}

// GlobalSecondaryIndex is stored metadata for a GSI.
type GlobalSecondaryIndex struct {
	IndexName             string                 `json:"IndexName"`
	KeySchema             []KeySchemaElement     `json:"KeySchema"`
	Projection            map[string]any         `json:"Projection,omitempty"`
	ProvisionedThroughput *ProvisionedThroughput `json:"ProvisionedThroughput,omitempty"`
	IndexStatus           string                 `json:"IndexStatus,omitempty"`
	IndexArn              string                 `json:"IndexArn,omitempty"`
}

// LocalSecondaryIndex is stored metadata for an LSI.
type LocalSecondaryIndex struct {
	IndexName  string             `json:"IndexName"`
	KeySchema  []KeySchemaElement `json:"KeySchema"`
	Projection map[string]any     `json:"Projection,omitempty"`
}

// Tag is a DynamoDB resource tag key-value pair.
type Tag struct {
	Key   string `json:"Key"`
	Value string `json:"Value"`
}

// TagResourceInput is the AWS TagResource request body.
type TagResourceInput struct {
	ResourceArn string `json:"ResourceArn"`
	Tags        []Tag  `json:"Tags"`
}

// UntagResourceInput is the AWS UntagResource request body.
type UntagResourceInput struct {
	ResourceArn string   `json:"ResourceArn"`
	TagKeys     []string `json:"TagKeys"`
}

// ListTagsOfResourceInput is the AWS ListTagsOfResource request body.
type ListTagsOfResourceInput struct {
	ResourceArn string `json:"ResourceArn"`
	NextToken   string `json:"NextToken,omitempty"`
}

// CreateTableInput is the AWS CreateTable request body subset.
type CreateTableInput struct {
	TableName                 string                 `json:"TableName"`
	KeySchema                 []KeySchemaElement     `json:"KeySchema"`
	AttributeDefinitions      []AttributeDefinition  `json:"AttributeDefinitions"`
	BillingMode               string                 `json:"BillingMode,omitempty"`
	ProvisionedThroughput     *ProvisionedThroughput `json:"ProvisionedThroughput,omitempty"`
	GlobalSecondaryIndexes    []GlobalSecondaryIndex `json:"GlobalSecondaryIndexes,omitempty"`
	LocalSecondaryIndexes     []LocalSecondaryIndex  `json:"LocalSecondaryIndexes,omitempty"`
	StreamSpecification       map[string]any         `json:"StreamSpecification,omitempty"`
	SSESpecification          *SSESpecification      `json:"SSESpecification,omitempty"`
	DeletionProtectionEnabled *bool                  `json:"DeletionProtectionEnabled,omitempty"`
	TableClass                string                 `json:"TableClass,omitempty"`
	OnDemandThroughput        map[string]any         `json:"OnDemandThroughput,omitempty"`
	WarmThroughput            map[string]any         `json:"WarmThroughput,omitempty"`
	Tags                      []Tag                  `json:"Tags,omitempty"`
}

// SSEDescription is stored server-side encryption metadata.
type SSEDescription struct {
	Status          string `json:"Status,omitempty"`
	SSEType         string `json:"SSEType,omitempty"`
	KMSMasterKeyArn string `json:"KMSMasterKeyArn,omitempty"`
}

// SSESpecification is the UpdateTable SSE request subset.
type SSESpecification struct {
	Enabled        *bool  `json:"Enabled,omitempty"`
	SSEType        string `json:"SSEType,omitempty"`
	KMSMasterKeyId string `json:"KMSMasterKeyId,omitempty"`
}

// StreamSpecificationInput is the stream config on create/update.
type StreamSpecificationInput struct {
	StreamEnabled  bool   `json:"StreamEnabled"`
	StreamViewType string `json:"StreamViewType,omitempty"`
}

// GlobalSecondaryIndexUpdate is one GSI change in UpdateTable.
type GlobalSecondaryIndexUpdate struct {
	Create *CreateGlobalSecondaryIndexAction `json:"Create,omitempty"`
	Update *UpdateGlobalSecondaryIndexAction `json:"Update,omitempty"`
	Delete *DeleteGlobalSecondaryIndexAction `json:"Delete,omitempty"`
}

// CreateGlobalSecondaryIndexAction adds a GSI via UpdateTable.
type CreateGlobalSecondaryIndexAction struct {
	IndexName             string                 `json:"IndexName"`
	KeySchema             []KeySchemaElement     `json:"KeySchema"`
	Projection            map[string]any         `json:"Projection,omitempty"`
	ProvisionedThroughput *ProvisionedThroughput `json:"ProvisionedThroughput,omitempty"`
}

// UpdateGlobalSecondaryIndexAction updates GSI throughput.
type UpdateGlobalSecondaryIndexAction struct {
	IndexName             string                 `json:"IndexName"`
	ProvisionedThroughput *ProvisionedThroughput `json:"ProvisionedThroughput,omitempty"`
}

// DeleteGlobalSecondaryIndexAction removes a GSI.
type DeleteGlobalSecondaryIndexAction struct {
	IndexName string `json:"IndexName"`
}

// UpdateTableInput is the AWS UpdateTable request body subset.
type UpdateTableInput struct {
	TableName                   string                       `json:"TableName"`
	AttributeDefinitions        []AttributeDefinition        `json:"AttributeDefinitions,omitempty"`
	BillingMode                 string                       `json:"BillingMode,omitempty"`
	ProvisionedThroughput       *ProvisionedThroughput       `json:"ProvisionedThroughput,omitempty"`
	GlobalSecondaryIndexUpdates []GlobalSecondaryIndexUpdate `json:"GlobalSecondaryIndexUpdates,omitempty"`
	StreamSpecification         *StreamSpecificationInput    `json:"StreamSpecification,omitempty"`
	SSESpecification            *SSESpecification            `json:"SSESpecification,omitempty"`
	DeletionProtectionEnabled   *bool                        `json:"DeletionProtectionEnabled,omitempty"`
	TableClass                  string                       `json:"TableClass,omitempty"`
	OnDemandThroughput          map[string]any               `json:"OnDemandThroughput,omitempty"`
	WarmThroughput              map[string]any               `json:"WarmThroughput,omitempty"`
}

// DescribeTableInput is the AWS DescribeTable request body.
type DescribeTableInput struct {
	TableName string `json:"TableName"`
}

// DeleteTableInput is the AWS DeleteTable request body.
type DeleteTableInput struct {
	TableName string `json:"TableName"`
}

// ListTablesInput is the AWS ListTables request body.
type ListTablesInput struct {
	ExclusiveStartTableName string `json:"ExclusiveStartTableName,omitempty"`
	Limit                   *int   `json:"Limit,omitempty"`
}

// TableDescription is the AWS table metadata returned by CreateTable/DescribeTable.
type TableDescription struct {
	TableName                 string                 `json:"TableName"`
	TableStatus               string                 `json:"TableStatus"`
	KeySchema                 []KeySchemaElement     `json:"KeySchema"`
	AttributeDefinitions      []AttributeDefinition  `json:"AttributeDefinitions"`
	BillingModeSummary        map[string]string      `json:"BillingModeSummary,omitempty"`
	ProvisionedThroughput     *ProvisionedThroughput `json:"ProvisionedThroughput,omitempty"`
	GlobalSecondaryIndexes    []GlobalSecondaryIndex `json:"GlobalSecondaryIndexes,omitempty"`
	LocalSecondaryIndexes     []LocalSecondaryIndex  `json:"LocalSecondaryIndexes,omitempty"`
	StreamSpecification       map[string]any         `json:"StreamSpecification,omitempty"`
	LatestStreamArn           string                 `json:"LatestStreamArn,omitempty"`
	SSEDescription            *SSEDescription        `json:"SSEDescription,omitempty"`
	DeletionProtectionEnabled *bool                  `json:"DeletionProtectionEnabled,omitempty"`
	TableClassSummary         *TableClassSummary     `json:"TableClassSummary,omitempty"`
	CreationDateTime          float64                `json:"CreationDateTime"`
	TableArn                  string                 `json:"TableArn"`
	TableId                   string                 `json:"TableId"`
	ItemCount                 int64                  `json:"ItemCount"`
	TableSizeBytes            int64                  `json:"TableSizeBytes"`
}

// TableClassSummary describes table class metadata returned by DescribeTable.
type TableClassSummary struct {
	TableClass         string   `json:"TableClass,omitempty"`
	LastUpdateDateTime *float64 `json:"LastUpdateDateTime,omitempty"`
}

// storedTable is the persisted metadata blob.
type storedTable struct {
	Description                TableDescription `json:"description"`
	Tags                       []Tag            `json:"Tags,omitempty"`
	PointInTimeRecoveryEnabled bool             `json:"PointInTimeRecoveryEnabled,omitempty"`
}

func parseCreateTableInput(body []byte) (CreateTableInput, error) {
	var input CreateTableInput
	if err := json.Unmarshal(body, &input); err != nil {
		return CreateTableInput{}, fmt.Errorf("invalid CreateTable request")
	}
	return input, nil
}

func parseDescribeTableInput(body []byte) (DescribeTableInput, error) {
	var input DescribeTableInput
	if err := json.Unmarshal(body, &input); err != nil {
		return DescribeTableInput{}, fmt.Errorf("invalid DescribeTable request")
	}
	return input, nil
}

func parseDeleteTableInput(body []byte) (DeleteTableInput, error) {
	var input DeleteTableInput
	if err := json.Unmarshal(body, &input); err != nil {
		return DeleteTableInput{}, fmt.Errorf("invalid DeleteTable request")
	}
	return input, nil
}

func parseListTablesInput(body []byte) (ListTablesInput, error) {
	var input ListTablesInput
	if err := json.Unmarshal(body, &input); err != nil {
		return ListTablesInput{}, fmt.Errorf("invalid ListTables request")
	}
	return input, nil
}

func parseUpdateTableInput(body []byte) (UpdateTableInput, error) {
	var input UpdateTableInput
	if err := json.Unmarshal(body, &input); err != nil {
		return UpdateTableInput{}, fmt.Errorf("invalid UpdateTable request")
	}
	return input, nil
}

func normalizeTableName(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "arn:") {
		if idx := strings.LastIndex(raw, "/"); idx >= 0 && idx+1 < len(raw) {
			return raw[idx+1:]
		}
	}
	return raw
}

func ValidateCreateTableInput(input CreateTableInput) error {
	name := normalizeTableName(input.TableName)
	if name == "" {
		return fmt.Errorf("TableName is required")
	}
	if len(input.KeySchema) == 0 {
		return fmt.Errorf("KeySchema is required")
	}
	if len(input.KeySchema) > 2 {
		return fmt.Errorf("KeySchema must contain one or two elements")
	}
	if input.KeySchema[0].KeyType != "HASH" {
		return fmt.Errorf("first KeySchema element must be HASH")
	}
	if len(input.KeySchema) == 2 && input.KeySchema[1].KeyType != "RANGE" {
		return fmt.Errorf("second KeySchema element must be RANGE")
	}

	keyAttrs := map[string]struct{}{}
	for _, el := range input.KeySchema {
		if strings.TrimSpace(el.AttributeName) == "" {
			return fmt.Errorf("KeySchema AttributeName is required")
		}
		keyAttrs[el.AttributeName] = struct{}{}
	}

	if len(input.AttributeDefinitions) == 0 {
		return fmt.Errorf("AttributeDefinitions is required")
	}

	defined := map[string]string{}
	for _, def := range input.AttributeDefinitions {
		name := strings.TrimSpace(def.AttributeName)
		if name == "" {
			return fmt.Errorf("AttributeDefinitions AttributeName is required")
		}
		switch def.AttributeType {
		case "S", "N", "B":
		default:
			return fmt.Errorf("unsupported AttributeType %q", def.AttributeType)
		}
		defined[name] = def.AttributeType
	}

	for attr := range keyAttrs {
		if _, ok := defined[attr]; !ok {
			return fmt.Errorf("AttributeDefinitions must include key attribute %q", attr)
		}
	}

	billing := effectiveBillingMode(input)
	switch billing {
	case billingPayPerRequest, billingProvisioned:
	default:
		return fmt.Errorf("unsupported BillingMode %q", billing)
	}
	if billing == billingProvisioned && input.ProvisionedThroughput == nil {
		return fmt.Errorf("ProvisionedThroughput is required when BillingMode is PROVISIONED")
	}

	return nil
}

func buildTableDescription(input CreateTableInput, region, tableID string, created time.Time) TableDescription {
	name := normalizeTableName(input.TableName)
	billing := effectiveBillingMode(input)

	desc := TableDescription{
		TableName:              name,
		TableStatus:            tableStatusActive,
		KeySchema:              input.KeySchema,
		AttributeDefinitions:   input.AttributeDefinitions,
		GlobalSecondaryIndexes: input.GlobalSecondaryIndexes,
		LocalSecondaryIndexes:  input.LocalSecondaryIndexes,
		StreamSpecification:    input.StreamSpecification,
		CreationDateTime:       float64(created.Unix()) + float64(created.Nanosecond())/1e9,
		TableArn:               tableARN(region, name),
		TableId:                tableID,
		ItemCount:              0,
		TableSizeBytes:         0,
	}
	if billing == billingPayPerRequest {
		desc.BillingModeSummary = map[string]string{"BillingMode": billingPayPerRequest}
	} else {
		desc.BillingModeSummary = map[string]string{"BillingMode": billingProvisioned}
		desc.ProvisionedThroughput = input.ProvisionedThroughput
	}
	if input.DeletionProtectionEnabled != nil {
		desc.DeletionProtectionEnabled = input.DeletionProtectionEnabled
	}
	if input.SSESpecification != nil && input.SSESpecification.Enabled != nil && *input.SSESpecification.Enabled {
		sseType := strings.TrimSpace(input.SSESpecification.SSEType)
		if sseType == "" {
			sseType = "KMS"
		}
		desc.SSEDescription = &SSEDescription{
			Status:  "ENABLED",
			SSEType: sseType,
		}
		if key := strings.TrimSpace(input.SSESpecification.KMSMasterKeyId); key != "" {
			desc.SSEDescription.KMSMasterKeyArn = key
		}
	}
	tc := strings.TrimSpace(input.TableClass)
	if tc == "" {
		tc = "STANDARD"
	}
	desc.TableClassSummary = &TableClassSummary{
		TableClass: tc,
	}
	return normalizeTableDescriptionForResponse(desc)
}

// normalizeTableDescriptionForResponse fills AWS response fields Terraform and SDKs expect.
func normalizeTableDescriptionForResponse(desc TableDescription) TableDescription {
	if desc.BillingModeSummary != nil && desc.BillingModeSummary["BillingMode"] == billingProvisioned {
		if desc.ProvisionedThroughput == nil {
			desc.ProvisionedThroughput = &ProvisionedThroughput{
				ReadCapacityUnits:  1,
				WriteCapacityUnits: 1,
			}
		}
	}
	filtered := desc.GlobalSecondaryIndexes[:0]
	for i := range desc.GlobalSecondaryIndexes {
		gsi := desc.GlobalSecondaryIndexes[i]
		if strings.TrimSpace(gsi.IndexName) == "" {
			continue
		}
		if gsi.IndexStatus == "" {
			gsi.IndexStatus = tableStatusActive
		}
		if desc.TableArn != "" && gsi.IndexArn == "" {
			gsi.IndexArn = desc.TableArn + "/index/" + gsi.IndexName
		}
		billing := ""
		if desc.BillingModeSummary != nil {
			billing = desc.BillingModeSummary["BillingMode"]
		}
		switch billing {
		case billingProvisioned:
			if gsi.ProvisionedThroughput == nil && desc.ProvisionedThroughput != nil {
				gsi.ProvisionedThroughput = desc.ProvisionedThroughput
			}
		case billingPayPerRequest:
			// Terraform AWS provider v5.x flattenTableGlobalSecondaryIndex only sets
			// global_secondary_index.name when ProvisionedThroughput is non-nil
			// (hashicorp/terraform-provider-aws#41110). Real AWS omits throughput on
			// on-demand indexes; we emit a zero stub on responses only so refresh works.
			if gsi.ProvisionedThroughput == nil {
				gsi.ProvisionedThroughput = terraformPayPerRequestGSIThroughputStub()
			}
		}
		filtered = append(filtered, gsi)
	}
	desc.GlobalSecondaryIndexes = filtered
	return desc
}

func terraformPayPerRequestGSIThroughputStub() *ProvisionedThroughput {
	return &ProvisionedThroughput{
		ReadCapacityUnits:  0,
		WriteCapacityUnits: 0,
	}
}

func tableARN(region, tableName string) string {
	if region == "" {
		region = "us-east-1"
	}
	return fmt.Sprintf("arn:aws:dynamodb:%s:000000000000:table/%s", region, tableName)
}

func buildStoredTable(desc TableDescription, tags []Tag) storedTable {
	return storedTable{
		Description: desc,
		Tags:        tags,
	}
}

func marshalStoredTableBlob(stored storedTable) ([]byte, error) {
	return json.Marshal(stored)
}

func unmarshalStoredTableBlob(data []byte) (storedTable, error) {
	var stored storedTable
	if err := json.Unmarshal(data, &stored); err != nil {
		return storedTable{}, err
	}
	return stored, nil
}

func unmarshalStoredTable(data []byte) (TableDescription, error) {
	stored, err := unmarshalStoredTableBlob(data)
	if err != nil {
		return TableDescription{}, err
	}
	return stored.Description, nil
}

func parseTableARN(arn string) (tableName string, err error) {
	arn = strings.TrimSpace(arn)
	if arn == "" {
		return "", fmt.Errorf("ResourceArn is required")
	}
	const prefix = "arn:aws:dynamodb:"
	if !strings.HasPrefix(arn, prefix) {
		return "", fmt.Errorf("invalid ResourceArn")
	}
	rest := arn[len(prefix):]
	const tableMarker = ":table/"
	idx := strings.Index(rest, tableMarker)
	if idx < 0 {
		return "", fmt.Errorf("unsupported ResourceArn")
	}
	suffix := rest[idx+len(tableMarker):]
	if suffix == "" {
		return "", fmt.Errorf("invalid ResourceArn")
	}
	if strings.Contains(suffix, "/") {
		return "", fmt.Errorf("unsupported ResourceArn")
	}
	return suffix, nil
}

func mergeTags(existing, incoming []Tag) []Tag {
	byKey := map[string]string{}
	order := []string{}
	for _, t := range existing {
		if strings.TrimSpace(t.Key) == "" {
			continue
		}
		if _, ok := byKey[t.Key]; !ok {
			order = append(order, t.Key)
		}
		byKey[t.Key] = t.Value
	}
	for _, t := range incoming {
		if strings.TrimSpace(t.Key) == "" {
			continue
		}
		if _, ok := byKey[t.Key]; !ok {
			order = append(order, t.Key)
		}
		byKey[t.Key] = t.Value
	}
	out := make([]Tag, 0, len(order))
	for _, k := range order {
		out = append(out, Tag{Key: k, Value: byKey[k]})
	}
	return out
}

func removeTagKeys(tags []Tag, keys []string) []Tag {
	remove := map[string]struct{}{}
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k != "" {
			remove[k] = struct{}{}
		}
	}
	out := make([]Tag, 0, len(tags))
	for _, t := range tags {
		if _, ok := remove[t.Key]; !ok {
			out = append(out, t)
		}
	}
	return out
}

func tagsForResponse(tags []Tag) []Tag {
	if len(tags) == 0 {
		return []Tag{}
	}
	return tags
}
