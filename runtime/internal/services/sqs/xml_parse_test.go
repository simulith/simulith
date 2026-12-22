package sqs

import "testing"

func TestParseListDeadLetterSourceQueuesResult_sample(t *testing.T) {
	body := `<?xml version="1.0"?>
<ListDeadLetterSourceQueuesResponse xmlns="http://queue.amazonaws.com/doc/2012-11-05/">
  <ListDeadLetterSourceQueuesResult>
    <QueueUrl>http://127.0.0.1:51886/000000000000/dlq-int-src</QueueUrl>
  </ListDeadLetterSourceQueuesResult>
  <ResponseMetadata>
    <RequestId>50b6a72aa69bcc6f9f7af69de70a45dd</RequestId>
  </ResponseMetadata>
</ListDeadLetterSourceQueuesResponse>
`
	urls, next := parseListDeadLetterSourceQueuesResult(body)
	if next != "" {
		t.Fatalf("nextToken = %q", next)
	}
	if len(urls) != 1 || urls[0] != "http://127.0.0.1:51886/000000000000/dlq-int-src" {
		t.Fatalf("urls = %v", urls)
	}
}
