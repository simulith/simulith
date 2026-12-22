package s3

import (
	"encoding/json"
	"testing"

	"github.com/simulith/simulith/runtime/internal/state"
)

func TestNotificationEventMatches(t *testing.T) {
	t.Parallel()
	cases := []struct {
		events   []string
		event    string
		want     bool
	}{
		{[]string{"s3:ObjectCreated:*"}, "ObjectCreated:Put", true},
		{[]string{"s3:ObjectCreated:*"}, "ObjectCreated:CompleteMultipartUpload", true},
		{[]string{"s3:ObjectCreated:Put"}, "ObjectCreated:Put", true},
		{[]string{"s3:ObjectCreated:Put"}, "ObjectCreated:CompleteMultipartUpload", false},
		{[]string{"s3:ObjectCreated:CompleteMultipartUpload"}, "ObjectCreated:CompleteMultipartUpload", true},
	}
	for _, tc := range cases {
		if got := notificationEventMatches(tc.events, tc.event); got != tc.want {
			t.Errorf("events=%v event=%q got %v want %v", tc.events, tc.event, got, tc.want)
		}
	}
}

func TestNotificationKeyMatches(t *testing.T) {
	t.Parallel()
	if !notificationKeyMatches("in/a.txt", "in/", "") {
		t.Fatal("expected prefix match")
	}
	if notificationKeyMatches("out/a.txt", "in/", "") {
		t.Fatal("expected prefix mismatch")
	}
	if !notificationKeyMatches("a.json", "", ".json") {
		t.Fatal("expected suffix match")
	}
}

func TestBuildS3ObjectCreatedEvent(t *testing.T) {
	t.Parallel()
	obj := state.S3Object{ETag: "abc123", Size: 42}
	raw, err := buildS3ObjectCreatedEvent("us-east-1", "000000000000", "owner", "bkt", "k.txt", obj, "ObjectCreated:Put", "cfg1")
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var payload struct {
		Records []struct {
			EventName string `json:"eventName"`
			S3        struct {
				ConfigurationID string `json:"configurationId"`
				Bucket          struct {
					Name string `json:"name"`
				} `json:"bucket"`
				Object struct {
					Key  string `json:"key"`
					Size int64  `json:"size"`
				} `json:"object"`
			} `json:"s3"`
		} `json:"Records"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(payload.Records) != 1 {
		t.Fatalf("records = %d", len(payload.Records))
	}
	rec := payload.Records[0]
	if rec.EventName != "ObjectCreated:Put" || rec.S3.Bucket.Name != "bkt" || rec.S3.Object.Key != "k.txt" {
		t.Fatalf("unexpected record: %+v", rec)
	}
	if rec.S3.ConfigurationID != "cfg1" || rec.S3.Object.Size != 42 {
		t.Fatalf("unexpected config/size: %+v", rec.S3)
	}
}

func TestParseLambdaFunctionName(t *testing.T) {
	t.Parallel()
	arn := "arn:aws:lambda:us-east-1:000000000000:function:my-fn"
	if got := parseLambdaFunctionName(arn); got != "my-fn" {
		t.Fatalf("got %q", got)
	}
	if got := parseLambdaFunctionName("plain-name"); got != "plain-name" {
		t.Fatalf("got %q", got)
	}
}
