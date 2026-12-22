package dynamodb

import "testing"

func TestParseTableARN(t *testing.T) {
	t.Parallel()

	tests := []struct {
		arn     string
		want    string
		wantErr bool
	}{
		{"arn:aws:dynamodb:us-east-1:000000000000:table/Music", "Music", false},
		{"arn:aws:dynamodb:eu-west-1:123456789012:table/my-table", "my-table", false},
		{"", "", true},
		{"not-an-arn", "", true},
		{"arn:aws:dynamodb:us-east-1:000000000000:table/Music/index/Gsi", "", true},
		{"arn:aws:s3:::bucket", "", true},
	}
	for _, tc := range tests {
		got, err := parseTableARN(tc.arn)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("parseTableARN(%q): expected error", tc.arn)
			}
			continue
		}
		if err != nil {
			t.Fatalf("parseTableARN(%q): %v", tc.arn, err)
		}
		if got != tc.want {
			t.Fatalf("parseTableARN(%q): got %q want %q", tc.arn, got, tc.want)
		}
	}
}

func TestMergeTags(t *testing.T) {
	t.Parallel()

	merged := mergeTags(
		[]Tag{{Key: "Environment", Value: "dev"}},
		[]Tag{{Key: "Name", Value: "Music"}, {Key: "Environment", Value: "prod"}},
	)
	if len(merged) != 2 {
		t.Fatalf("len: got %d", len(merged))
	}
	if merged[0].Key != "Environment" || merged[0].Value != "prod" {
		t.Fatalf("Environment: got %+v", merged[0])
	}
	if merged[1].Key != "Name" || merged[1].Value != "Music" {
		t.Fatalf("Name: got %+v", merged[1])
	}
}

func TestRemoveTagKeys(t *testing.T) {
	t.Parallel()

	out := removeTagKeys(
		[]Tag{{Key: "A", Value: "1"}, {Key: "B", Value: "2"}},
		[]string{"A"},
	)
	if len(out) != 1 || out[0].Key != "B" {
		t.Fatalf("got %+v", out)
	}
}

func TestTagsForResponse(t *testing.T) {
	t.Parallel()

	if tagsForResponse(nil) == nil {
		t.Fatal("expected non-nil empty slice")
	}
	if len(tagsForResponse(nil)) != 0 {
		t.Fatal("expected empty slice")
	}
}
