package dynamodb

import (
	"fmt"
	"strings"
)

type resolvedIndex struct {
	indexName string
	keySchema []KeySchemaElement
}

func resolveIndex(desc TableDescription, indexName string) (resolvedIndex, error) {
	indexName = strings.TrimSpace(indexName)
	if indexName == "" {
		return resolvedIndex{}, fmt.Errorf("IndexName is required")
	}
	for _, gsi := range desc.GlobalSecondaryIndexes {
		if gsi.IndexName == indexName {
			return resolvedIndex{indexName: indexName, keySchema: gsi.KeySchema}, nil
		}
	}
	for _, lsi := range desc.LocalSecondaryIndexes {
		if lsi.IndexName == indexName {
			return resolvedIndex{indexName: indexName, keySchema: lsi.KeySchema}, nil
		}
	}
	return resolvedIndex{}, fmt.Errorf("The table does not have the specified index: %s", indexName)
}
