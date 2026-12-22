package dynamodb

import (
	"encoding/json"
	"testing"
)

func TestParseConditionExpression_exists(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(
		map[string]string{"#a": "Artist"},
		map[string]json.RawMessage{},
	)
	match, err := parseConditionExpression("attribute_exists(#a)", ctx)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	ok, err := match(map[string]json.RawMessage{"Artist": json.RawMessage(`{"S":"A"}`)})
	if err != nil || !ok {
		t.Fatalf("expected match")
	}
	ok, err = match(map[string]json.RawMessage{})
	if err != nil || ok {
		t.Fatalf("expected no match")
	}
}

func TestParseConditionExpression_notExists(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(nil, nil)
	match, err := parseConditionExpression("attribute_not_exists(Title)", ctx)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	ok, err := match(map[string]json.RawMessage{"Artist": json.RawMessage(`{"S":"A"}`)})
	if err != nil || !ok {
		t.Fatalf("expected match when Title missing")
	}
	ok, err = match(map[string]json.RawMessage{
		"Artist": json.RawMessage(`{"S":"A"}`),
		"Title":  json.RawMessage(`{"S":"x"}`),
	})
	if err != nil || ok {
		t.Fatalf("expected no match when Title present")
	}
}

func TestParseConditionExpression_notExistsWithSpaceBeforeParen(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(map[string]string{"#0": "Forum"}, nil)
	match, err := parseConditionExpression("attribute_not_exists (#0)", ctx)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	ok, err := match(map[string]json.RawMessage{})
	if err != nil || !ok {
		t.Fatalf("expected match when Forum missing")
	}
}

func TestApplyUpdateExpression_setAndRemove(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(
		map[string]string{"#y": "Year", "#at": "AlbumTitle", "#old": "Temp"},
		map[string]json.RawMessage{
			":y": json.RawMessage(`{"N":"2015"}`),
			":t": json.RawMessage(`{"S":"Louder Than Ever"}`),
		},
	)
	attrs := map[string]json.RawMessage{
		"Artist":     json.RawMessage(`{"S":"Acme"}`),
		"AlbumTitle": json.RawMessage(`{"S":"Old"}`),
		"Temp":       json.RawMessage(`{"S":"x"}`),
	}
	keySet := map[string]struct{}{"Artist": {}}
	err := applyUpdateExpression("SET #y = :y, #at = :t REMOVE #old", ctx, keySet, attrs)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if _, ok := attrs["Temp"]; ok {
		t.Fatal("Temp should be removed")
	}
	year, ok := attrs["Year"]
	if !ok {
		t.Fatal("Year missing")
	}
	var yearMap map[string]string
	json.Unmarshal(year, &yearMap)
	if yearMap["N"] != "2015" {
		t.Fatalf("Year: %v", yearMap)
	}
}

func TestApplyUpdateExpression_rejectsKeyUpdate(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(nil, map[string]json.RawMessage{
		":v": json.RawMessage(`{"S":"x"}`),
	})
	attrs := map[string]json.RawMessage{"Artist": json.RawMessage(`{"S":"A"}`)}
	keySet := map[string]struct{}{"Artist": {}}
	err := applyUpdateExpression("SET Artist = :v", ctx, keySet, attrs)
	if err == nil {
		t.Fatal("expected error updating key")
	}
}
