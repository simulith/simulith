package dynamodb

import "testing"

func TestNormalizeTableDescription_payPerRequestGSIThroughputStub(t *testing.T) {
	t.Parallel()

	desc := TableDescription{
		TableName:          "user",
		TableArn:           "arn:aws:dynamodb:us-east-1:000000000000:table/user",
		BillingModeSummary: map[string]string{"BillingMode": billingPayPerRequest},
		GlobalSecondaryIndexes: []GlobalSecondaryIndex{{
			IndexName: "groupId-cognito_sub-index",
			KeySchema: []KeySchemaElement{{AttributeName: "groupId", KeyType: "HASH"}},
		}},
	}
	out := normalizeTableDescriptionForResponse(desc)
	if len(out.GlobalSecondaryIndexes) != 1 {
		t.Fatalf("GSI count: %d", len(out.GlobalSecondaryIndexes))
	}
	gsi := out.GlobalSecondaryIndexes[0]
	if gsi.IndexArn == "" {
		t.Fatal("expected IndexArn")
	}
	if gsi.ProvisionedThroughput == nil || gsi.ProvisionedThroughput.ReadCapacityUnits != 0 {
		t.Fatalf("throughput stub: %+v", gsi.ProvisionedThroughput)
	}
}

func TestApplyUpdateTable_deletionProtection(t *testing.T) {
	t.Parallel()

	desc := TableDescription{
		TableName:   "Users",
		TableStatus: tableStatusActive,
		KeySchema:   []KeySchemaElement{{AttributeName: "Id", KeyType: "HASH"}},
	}
	enabled := true
	updated, err := applyUpdateTable(desc, UpdateTableInput{
		DeletionProtectionEnabled: &enabled,
	})
	if err != nil {
		t.Fatalf("applyUpdateTable: %v", err)
	}
	if updated.DeletionProtectionEnabled == nil || !*updated.DeletionProtectionEnabled {
		t.Fatalf("DeletionProtectionEnabled: got %v", updated.DeletionProtectionEnabled)
	}
}

func TestApplyUpdateTable_sseEnabled(t *testing.T) {
	t.Parallel()

	desc := TableDescription{TableName: "Users", TableStatus: tableStatusActive}
	enabled := true
	updated, err := applyUpdateTable(desc, UpdateTableInput{
		SSESpecification: &SSESpecification{Enabled: &enabled},
	})
	if err != nil {
		t.Fatalf("applyUpdateTable: %v", err)
	}
	if updated.SSEDescription == nil || updated.SSEDescription.Status != "ENABLED" {
		t.Fatalf("SSEDescription: got %+v", updated.SSEDescription)
	}
}

func TestApplyUpdateTable_addGSI(t *testing.T) {
	t.Parallel()

	desc := TableDescription{
		TableName:            "Users",
		TableStatus:          tableStatusActive,
		BillingModeSummary:   map[string]string{"BillingMode": billingPayPerRequest},
		KeySchema:            []KeySchemaElement{{AttributeName: "cognito_sub", KeyType: "HASH"}},
		AttributeDefinitions: []AttributeDefinition{{AttributeName: "cognito_sub", AttributeType: "S"}},
	}
	updated, err := applyUpdateTable(desc, UpdateTableInput{
		AttributeDefinitions: []AttributeDefinition{{AttributeName: "groupId", AttributeType: "S"}},
		GlobalSecondaryIndexUpdates: []GlobalSecondaryIndexUpdate{{
			Create: &CreateGlobalSecondaryIndexAction{
				IndexName: "groupId-cognito_sub-index",
				KeySchema: []KeySchemaElement{
					{AttributeName: "groupId", KeyType: "HASH"},
					{AttributeName: "cognito_sub", KeyType: "RANGE"},
				},
				Projection: map[string]any{"ProjectionType": "ALL"},
			},
		}},
	})
	if err != nil {
		t.Fatalf("applyUpdateTable: %v", err)
	}
	if len(updated.GlobalSecondaryIndexes) != 1 {
		t.Fatalf("GSI count: got %d", len(updated.GlobalSecondaryIndexes))
	}
}

func TestApplyUpdateTable_tableClass(t *testing.T) {
	t.Parallel()

	desc := TableDescription{TableName: "Users", TableStatus: tableStatusActive}
	updated, err := applyUpdateTable(desc, UpdateTableInput{
		TableClass: "STANDARD_INFREQUENT_ACCESS",
	})
	if err != nil {
		t.Fatalf("applyUpdateTable: %v", err)
	}
	if updated.TableClassSummary == nil || updated.TableClassSummary.TableClass != "STANDARD_INFREQUENT_ACCESS" {
		t.Fatalf("TableClassSummary: got %+v", updated.TableClassSummary)
	}
}

func TestValidateUpdateTableUnsupportedFields_permitsPostelAttributes(t *testing.T) {
	t.Parallel()

	body := []byte(`{
		"TableName": "Users",
		"TableClass": "STANDARD",
		"OnDemandThroughput": {"MaxReadRequestUnits": 100},
		"WarmThroughput": {"ReadUnitsPerSecond": 100}
	}`)
	if err := validateUpdateTableUnsupportedFields(body); err != nil {
		t.Fatalf("validateUpdateTableUnsupportedFields should permit Postel attributes: %v", err)
	}
}

func TestApplyUpdateTable_throughputNoOps(t *testing.T) {
	t.Parallel()

	desc := TableDescription{TableName: "Users", TableStatus: tableStatusActive}
	updated, err := applyUpdateTable(desc, UpdateTableInput{
		OnDemandThroughput: map[string]any{"MaxReadRequestUnits": 500},
		WarmThroughput:     map[string]any{"ReadUnitsPerSecond": 1000},
	})
	if err != nil {
		t.Fatalf("applyUpdateTable: %v", err)
	}
	if updated.TableName != "Users" {
		t.Fatalf("expected Users, got %s", updated.TableName)
	}
}
