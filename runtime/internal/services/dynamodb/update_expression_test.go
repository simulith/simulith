package dynamodb

import (
	"encoding/json"
	"math/big"
	"testing"
)

func TestApplyUpdateExpression_addNumber(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(nil, map[string]json.RawMessage{
		":n": json.RawMessage(`{"N":"5"}`),
	})
	attrs := map[string]json.RawMessage{
		"Artist": json.RawMessage(`{"S":"A"}`),
		"Score":  json.RawMessage(`{"N":"10"}`),
	}
	keySet := map[string]struct{}{"Artist": {}}
	if err := applyUpdateExpression("ADD Score :n", ctx, keySet, attrs); err != nil {
		t.Fatalf("apply: %v", err)
	}
	n, err := numberAttributeValue(attrs["Score"])
	if err != nil {
		t.Fatal(err)
	}
	if n.Cmp(rat("15")) != 0 {
		t.Fatalf("Score: got %s want 15", n.FloatString(6))
	}
}

func TestApplyUpdateExpression_addNumberCreatesAttribute(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(nil, map[string]json.RawMessage{
		":n": json.RawMessage(`{"N":"3"}`),
	})
	attrs := map[string]json.RawMessage{"Artist": json.RawMessage(`{"S":"A"}`)}
	keySet := map[string]struct{}{"Artist": {}}
	if err := applyUpdateExpression("ADD Counter :n", ctx, keySet, attrs); err != nil {
		t.Fatalf("apply: %v", err)
	}
	n, err := numberAttributeValue(attrs["Counter"])
	if err != nil {
		t.Fatal(err)
	}
	if n.Cmp(rat("3")) != 0 {
		t.Fatalf("Counter: got %s want 3", n.FloatString(6))
	}
}

func TestApplyUpdateExpression_addSet(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(nil, map[string]json.RawMessage{
		":tags": json.RawMessage(`{"SS":["beta"]}`),
	})
	attrs := map[string]json.RawMessage{
		"Artist": json.RawMessage(`{"S":"A"}`),
		"Tags":   json.RawMessage(`{"SS":["alpha"]}`),
	}
	keySet := map[string]struct{}{"Artist": {}}
	if err := applyUpdateExpression("ADD Tags :tags", ctx, keySet, attrs); err != nil {
		t.Fatalf("apply: %v", err)
	}
	items, err := setAttributeValues(attrs["Tags"], "SS")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0] != "alpha" || items[1] != "beta" {
		t.Fatalf("Tags: got %v", items)
	}
}

func TestApplyUpdateExpression_deleteSetElements(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(nil, map[string]json.RawMessage{
		":drop": json.RawMessage(`{"SS":["alpha"]}`),
	})
	attrs := map[string]json.RawMessage{
		"Artist": json.RawMessage(`{"S":"A"}`),
		"Tags":   json.RawMessage(`{"SS":["alpha","beta"]}`),
	}
	keySet := map[string]struct{}{"Artist": {}}
	if err := applyUpdateExpression("DELETE Tags :drop", ctx, keySet, attrs); err != nil {
		t.Fatalf("apply: %v", err)
	}
	items, err := setAttributeValues(attrs["Tags"], "SS")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0] != "beta" {
		t.Fatalf("Tags: got %v", items)
	}
}

func TestApplyUpdateExpression_deleteAttribute(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(nil, nil)
	attrs := map[string]json.RawMessage{
		"Artist": json.RawMessage(`{"S":"A"}`),
		"Temp":   json.RawMessage(`{"S":"drop"}`),
	}
	keySet := map[string]struct{}{"Artist": {}}
	if err := applyUpdateExpression("DELETE Temp", ctx, keySet, attrs); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if _, ok := attrs["Temp"]; ok {
		t.Fatal("Temp should be deleted")
	}
}

func TestApplyUpdateExpression_setAddDeleteCombined(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(
		map[string]string{"#t": "Title"},
		map[string]json.RawMessage{
			":title": json.RawMessage(`{"S":"Updated"}`),
			":n":     json.RawMessage(`{"N":"1"}`),
		},
	)
	attrs := map[string]json.RawMessage{
		"Artist": json.RawMessage(`{"S":"A"}`),
		"Score":  json.RawMessage(`{"N":"2"}`),
		"Temp":   json.RawMessage(`{"S":"x"}`),
	}
	keySet := map[string]struct{}{"Artist": {}}
	expr := "SET #t = :title ADD Score :n DELETE Temp"
	if err := applyUpdateExpression(expr, ctx, keySet, attrs); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if _, ok := attrs["Temp"]; ok {
		t.Fatal("Temp should be deleted")
	}
	score, err := numberAttributeValue(attrs["Score"])
	if err != nil || score.Cmp(rat("3")) != 0 {
		t.Fatalf("Score: %v err=%v", score, err)
	}
}

func rat(s string) *big.Rat {
	r := new(big.Rat)
	if _, ok := r.SetString(s); !ok {
		panic("bad rat " + s)
	}
	return r
}
