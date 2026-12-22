package cognito

import "testing"

func TestSchemaAttributeName(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in, want string
	}{
		{"email", "email"},
		{"name", "name"},
		{"docNumber", "custom:docNumber"},
		{"custom:docNumber", "custom:docNumber"},
		{"identTypeId", "custom:identTypeId"},
	}
	for _, tc := range cases {
		if got := schemaAttributeName(tc.in); got != tc.want {
			t.Errorf("schemaAttributeName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSchemaToSchemaAttributes(t *testing.T) {
	t.Parallel()
	items := []map[string]any{
		{"Name": "email", "AttributeDataType": "String", "Required": true},
		{"Name": "tenantId", "AttributeDataType": "String", "Mutable": true},
	}
	out := schemaToSchemaAttributes(items)
	if len(out) != 2 {
		t.Fatalf("len=%d", len(out))
	}
	if out[0]["Name"] != "email" {
		t.Fatalf("standard attr: %+v", out[0])
	}
	if out[1]["Name"] != "custom:tenantId" {
		t.Fatalf("custom attr: %+v", out[1])
	}
}

func TestMergeCustomAttributesIntoConfig(t *testing.T) {
	t.Parallel()
	cfg := map[string]any{
		"Schema": []any{
			map[string]any{"Name": "email", "AttributeDataType": "String"},
		},
	}
	mergeCustomAttributesIntoConfig(cfg, []map[string]any{
		{"Name": "tenantId", "AttributeDataType": "String", "Mutable": true},
	})
	items := extractSchemaItems(cfg)
	if len(items) != 2 {
		t.Fatalf("len=%d", len(items))
	}
	mergeCustomAttributesIntoConfig(cfg, []map[string]any{
		{"Name": "tenantId", "AttributeDataType": "Number", "Mutable": false},
	})
	items = extractSchemaItems(cfg)
	if len(items) != 2 {
		t.Fatalf("dedupe len=%d", len(items))
	}
	if items[1]["AttributeDataType"] != "Number" {
		t.Fatalf("updated attr: %+v", items[1])
	}
}
