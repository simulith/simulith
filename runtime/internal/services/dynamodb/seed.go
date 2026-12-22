package dynamodb

import (
	"encoding/json"
	"fmt"
	"time"
)

// PrepareTableStorageJSON normalizes a CreateTable-shaped or storedTable JSON blob for PutTable.
func PrepareTableStorageJSON(raw json.RawMessage, region string) ([]byte, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("table definition is required")
	}
	var wrapped storedTable
	if err := json.Unmarshal(raw, &wrapped); err == nil && len(wrapped.Description.KeySchema) > 0 {
		return json.Marshal(wrapped)
	}
	var input CreateTableInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, fmt.Errorf("invalid table definition: %w", err)
	}
	tableID, err := newTableID()
	if err != nil {
		return nil, fmt.Errorf("generate table id: %w", err)
	}
	desc := buildTableDescription(input, region, tableID, time.Now().UTC())
	return marshalStoredTableBlob(buildStoredTable(desc, input.Tags))
}

// ItemStorageKey computes the SQLite item_key for an item using PutTable metadata JSON.
func ItemStorageKey(storedTableJSON []byte, item map[string]json.RawMessage) (string, error) {
	desc, err := unmarshalStoredTable(storedTableJSON)
	if err != nil {
		return "", err
	}
	keyNames, err := keyAttributeNames(desc.KeySchema)
	if err != nil {
		return "", err
	}
	return canonicalItemKey(item, keyNames)
}
