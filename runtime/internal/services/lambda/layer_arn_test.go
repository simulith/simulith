package lambda

import "testing"

func TestNormalizeLayerName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in, want string
	}{
		{"layer-transversal", "layer-transversal"},
		{"arn:aws:lambda:us-east-1:000000000000:layer:layer-transversal", "layer-transversal"},
		{"arn:aws:lambda:us-east-1:000000000000:layer:layer-transversal:1", "layer-transversal"},
	}
	for _, tc := range tests {
		if got := normalizeLayerName(tc.in); got != tc.want {
			t.Fatalf("normalizeLayerName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
