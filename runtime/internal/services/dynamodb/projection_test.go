package dynamodb

import (
	"encoding/json"
	"testing"
)

func TestParseProjectionExpression(t *testing.T) {
	t.Parallel()

	ctx := newExpressionContext(map[string]string{"#N": "Name"}, nil)

	tests := []struct {
		expr    string
		want    []string
		wantErr bool
	}{
		{"Title", []string{"Title"}, false},
		{"Title, Year", []string{"Title", "Year"}, false},
		{" #N , Title ", []string{"Name", "Title"}, false},
		{"", nil, true},
		{"Title,,Year", nil, true},
		{"#missing", nil, true},
	}
	for _, tc := range tests {
		got, err := parseProjectionExpression(tc.expr, ctx)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseProjectionExpression(%q): want error", tc.expr)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseProjectionExpression(%q): %v", tc.expr, err)
			continue
		}
		if len(got) != len(tc.want) {
			t.Fatalf("parseProjectionExpression(%q): got %v want %v", tc.expr, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("parseProjectionExpression(%q)[%d]: got %q want %q", tc.expr, i, got[i], tc.want[i])
			}
		}
	}
}

func TestProjectAttributes(t *testing.T) {
	t.Parallel()

	attrs := map[string]json.RawMessage{
		"Artist": []byte(`{"S":"Acme"}`),
		"Title":  []byte(`{"S":"Song"}`),
		"Year":   []byte(`{"N":"2020"}`),
	}
	got := projectAttributes(attrs, []string{"Title", "Missing"})
	if len(got) != 1 {
		t.Fatalf("len: got %d want 1", len(got))
	}
	if _, ok := got["Title"]; !ok {
		t.Fatal("expected Title in projection")
	}
}
