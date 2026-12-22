package sqs_test

import (
	"net/url"
	"testing"

	"github.com/simulith/simulith/runtime/internal/services/sqs"
)

func TestParseQueueNameFromURL(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		url     string
		want    string
		wantErr bool
	}{
		{name: "standard", url: "http://127.0.0.1:4566/000000000000/my-queue", want: "my-queue"},
		{name: "trailing_slash", url: "http://127.0.0.1:4566/000000000000/my-queue/", want: "my-queue"},
		{name: "empty", url: "", wantErr: true},
		{name: "no_path", url: "http://127.0.0.1:4566", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := sqs.ParseQueueNameFromURL(tc.url)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseQueueNameFromURL: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestMD5OfBody(t *testing.T) {
	t.Parallel()
	if got := sqs.MD5OfBody("hello"); got != "5d41402abc4b2a76b9719d911017c592" {
		t.Fatalf("md5 = %q", got)
	}
}

func TestValidateMessageBody(t *testing.T) {
	t.Parallel()
	if err := sqs.ValidateMessageBody(""); err == nil {
		t.Fatal("expected empty body error")
	}
	if err := sqs.ValidateMessageBody("ok"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseDelaySeconds(t *testing.T) {
	t.Parallel()
	values := url.Values{}
	n, err := sqs.ParseDelaySeconds(values)
	if err != nil || n != 0 {
		t.Fatalf("default delay: n=%d err=%v", n, err)
	}
	values.Set("DelaySeconds", "30")
	n, err = sqs.ParseDelaySeconds(values)
	if err != nil || n != 30 {
		t.Fatalf("delay 30: n=%d err=%v", n, err)
	}
}

func TestParseMessageAttributes(t *testing.T) {
	t.Parallel()
	values := url.Values{}
	values.Set("MessageAttribute.1.Name", "trace")
	values.Set("MessageAttribute.1.Value", "abc")
	values.Set("MessageAttribute.1.Type", "String")
	attrs := sqs.ParseMessageAttributes(values)
	if attrs["trace"]["Value"] != "abc" || attrs["trace"]["Type"] != "String" {
		t.Fatalf("attrs = %#v", attrs)
	}
}

func TestParseMessageAttributes_boto3StringValue(t *testing.T) {
	t.Parallel()
	values := url.Values{}
	values.Set("MessageAttribute.1.Name", "AttributeName")
	values.Set("MessageAttribute.1.Value.StringValue", "trace-1")
	values.Set("MessageAttribute.1.Value.DataType", "String")
	attrs := sqs.ParseMessageAttributes(values)
	if attrs["AttributeName"]["Value"] != "trace-1" || attrs["AttributeName"]["Type"] != "String" {
		t.Fatalf("attrs = %#v", attrs)
	}
}
