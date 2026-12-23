package dynamodb

import (
	"encoding/json"
	"math/big"
	"strings"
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

func TestApplyUpdateExpression_ifNotExists(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(
		map[string]string{"#c": "count", "#n": "name"},
		map[string]json.RawMessage{
			":zero": json.RawMessage(`{"N":"0"}`),
			":inc":  json.RawMessage(`{"N":"3"}`),
			":def":  json.RawMessage(`{"S":"unnamed"}`),
			":from": json.RawMessage(`{"S":"fromA"}`),
		},
	)
	attrs := map[string]json.RawMessage{
		"Id":    json.RawMessage(`{"S":"1"}`),
		"count": json.RawMessage(`{"N":"5"}`),
	}
	keySet := map[string]struct{}{"Id": {}}

	expr := "SET #n = if_not_exists(#n, :def), b = if_not_exists(a, :from), c = if_not_exists(c, :zero) + :inc"
	if err := applyUpdateExpression(expr, ctx, keySet, attrs); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if _, ok := attrs["name"]; !ok {
		t.Fatal("name should be set from default")
	}
	if got := string(attrs["name"]); got != `{"S":"unnamed"}` {
		t.Fatalf("name: %s", got)
	}
	if got := string(attrs["b"]); got != `{"S":"fromA"}` {
		t.Fatalf("b: %s", got)
	}
	n, err := numberAttributeValue(attrs["c"])
	if err != nil || n.Cmp(rat("3")) != 0 {
		t.Fatalf("c: %v err=%v", n, err)
	}
	if cn, err := numberAttributeValue(attrs["count"]); err != nil || cn.Cmp(rat("5")) != 0 {
		t.Fatalf("count unchanged: %v", cn)
	}
}

func TestApplyUpdateExpression_ifNotExistsValidatesUnusedOperand(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(nil, map[string]json.RawMessage{
		":v": json.RawMessage(`{"S":"new"}`),
	})
	attrs := map[string]json.RawMessage{
		"Id": json.RawMessage(`{"S":"1"}`),
		"a":  json.RawMessage(`{"S":"old"}`),
	}
	keySet := map[string]struct{}{"Id": {}}
	err := applyUpdateExpression("SET a = if_not_exists(a, :missing)", ctx, keySet, attrs)
	if err == nil || !strings.Contains(err.Error(), "An expression attribute value used in expression is not defined") {
		t.Fatalf("got err=%v", err)
	}
}

func TestApplyUpdateExpression_setAssignmentsUseItemSnapshot(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(nil, map[string]json.RawMessage{
		":two": json.RawMessage(`{"N":"2"}`),
		":val": json.RawMessage(`{"S":"snap"}`),
	})
	attrs := map[string]json.RawMessage{"Id": json.RawMessage(`{"S":"1"}`)}
	keySet := map[string]struct{}{"Id": {}}
	expr := "SET b = :two, c = if_not_exists(b, :val)"
	if err := applyUpdateExpression(expr, ctx, keySet, attrs); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got := string(attrs["c"]); got != `{"S":"snap"}` {
		t.Fatalf("c should use pre-update snapshot for b: %s", got)
	}
}

func TestApplyUpdateExpression_ifNotExistsPreservesExisting(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(nil, map[string]json.RawMessage{
		":v": json.RawMessage(`{"S":"new"}`),
	})
	attrs := map[string]json.RawMessage{
		"Id": json.RawMessage(`{"S":"1"}`),
		"a":  json.RawMessage(`{"S":"old"}`),
	}
	keySet := map[string]struct{}{"Id": {}}
	if err := applyUpdateExpression("SET a = if_not_exists(a, :v)", ctx, keySet, attrs); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got := string(attrs["a"]); got != `{"S":"old"}` {
		t.Fatalf("a: %s", got)
	}
}

func TestApplyUpdateExpression_ifNotExistsArithmeticSubtract(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(nil, map[string]json.RawMessage{
		":zero": json.RawMessage(`{"N":"0"}`),
		":dec":  json.RawMessage(`{"N":"2"}`),
	})
	attrs := map[string]json.RawMessage{"Id": json.RawMessage(`{"S":"1"}`)}
	keySet := map[string]struct{}{"Id": {}}
	if err := applyUpdateExpression("SET x = if_not_exists(x, :zero) - :dec", ctx, keySet, attrs); err != nil {
		t.Fatalf("apply: %v", err)
	}
	n, err := numberAttributeValue(attrs["x"])
	if err != nil || n.Cmp(rat("-2")) != 0 {
		t.Fatalf("x: %v", n)
	}
}

func TestEvalIfNotExists_validationErrors(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(nil, map[string]json.RawMessage{
		":v": json.RawMessage(`{"S":"x"}`),
	})
	attrs := map[string]json.RawMessage{"Id": json.RawMessage(`{"S":"1"}`)}

	cases := []struct {
		expr string
		want string
	}{
		{"SET a = if_not_exists(:v)", "Incorrect number of operands"},
		{"SET a = if_not_exists(:v, :v)", "Operator or function requires a document path"},
		{"SET a = if_not_exists(a, :missing)", "An expression attribute value used in expression is not defined"},
		{"SET a = if_not_exists(a, :zero) + :inc", "An expression attribute value used in expression is not defined"},
		{"SET x = IF_NOT_EXISTS(x, :v)", "Invalid function name; function: IF_NOT_EXISTS"},
		{"SET b = c", "refers to an attribute that does not exist in the item"},
	}
	keySet := map[string]struct{}{"Id": {}}
	for _, tc := range cases {
		working := cloneAttrMap(attrs)
		err := applyUpdateExpression(tc.expr, ctx, keySet, working)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("expr %q: got err=%v want substring %q", tc.expr, err, tc.want)
		}
	}
}
