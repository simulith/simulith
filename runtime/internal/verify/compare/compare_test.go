package compare

import (
	"strings"
	"testing"
)

func TestStripKeys_removesVolatileFields(t *testing.T) {
	t.Parallel()

	in := []byte(`{"Table":{"TableName":"t","TableArn":"arn:aws:...","CreationDateTime":1.0,"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}]}}`)
	out, err := StripKeys(in, DefaultIgnoreKeys...)
	if err != nil {
		t.Fatalf("StripKeys: %v", err)
	}
	if string(out) != `{"Table":{"KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],"TableName":"t"}}` {
		t.Fatalf("unexpected: %s", out)
	}
}

func TestSortItemSets_ordersItems(t *testing.T) {
	t.Parallel()

	in := []byte(`{"Items":[{"Pk":{"S":"b"}},{"Pk":{"S":"a"}}]}`)
	out, err := SortItemSets(in)
	if err != nil {
		t.Fatalf("SortItemSets: %v", err)
	}
	if string(out) != `{"Items":[{"Pk":{"S":"a"}},{"Pk":{"S":"b"}}]}` {
		t.Fatalf("unexpected: %s", out)
	}
}

func TestEqual_matchesAfterNormalization(t *testing.T) {
	t.Parallel()

	aws := []byte(`{"Item":{"Id":{"S":"1"},"Name":{"S":"x"}},"ConsumedCapacity":{"CapacityUnits":1}}`)
	sim := []byte(`{"Item":{"Id":{"S":"1"},"Name":{"S":"x"}}}`)
	ok, diff := Equal(aws, sim)
	if !ok {
		t.Fatalf("expected equal, diff:\n%s", diff)
	}
}

func TestEqual_matchesDescribeTableShape(t *testing.T) {
	t.Parallel()

	aws := []byte(`{"ResultMetadata":{},"Table":{"AttributeDefinitions":[{"AttributeName":"Artist","AttributeType":"S"}],"DeletionProtectionEnabled":false,"KeySchema":[{"AttributeName":"Artist","KeyType":"HASH"}],"TableName":"t"}}`)
	sim := []byte(`{"ResultMetadata":{},"Table":{"AttributeDefinitions":[{"AttributeName":"Artist","AttributeType":"S"}],"DeletionProtectionEnabled":null,"KeySchema":[{"AttributeName":"Artist","KeyType":"HASH"}],"TableName":"t","GlobalSecondaryIndexes":null}}`)
	ok, diff := Equal(aws, sim)
	if !ok {
		t.Fatalf("expected equal, diff:\n%s", diff)
	}
}

func TestEqual_reportsDiff(t *testing.T) {
	t.Parallel()

	aws := []byte(`{"Item":{"Id":{"S":"1"},"Name":{"S":"x"}}}`)
	sim := []byte(`{"Item":{"Id":{"S":"1"},"Name":{"S":"y"}}}`)
	ok, diff := Equal(aws, sim)
	if ok {
		t.Fatal("expected mismatch")
	}
	if diff == "" {
		t.Fatal("expected diff message")
	}
	if !strings.Contains(diff, "Item.Name.S") {
		t.Fatalf("expected path in diff, got %q", diff)
	}
}
