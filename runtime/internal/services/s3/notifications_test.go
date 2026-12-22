package s3

import (
	"testing"
)

func TestParseNotificationConfigurationXML_CloudFunctionConfiguration(t *testing.T) {
	t.Parallel()

	body := []byte(`<NotificationConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <CloudFunctionConfiguration>
    <Id>s3-object-created</Id>
    <CloudFunction>arn:aws:lambda:us-east-1:000000000000:function:evt-fn</CloudFunction>
    <Event>s3:ObjectCreated:*</Event>
    <Filter>
      <S3Key>
        <FilterRule><Name>prefix</Name><Value>in/</Value></FilterRule>
      </S3Key>
    </Filter>
  </CloudFunctionConfiguration>
</NotificationConfiguration>`)

	cfg, err := parseNotificationConfigurationXML(body)
	if err != nil {
		t.Fatalf("parseNotificationConfigurationXML: %v", err)
	}
	if len(cfg.LambdaFunctionConfigurations) != 1 {
		t.Fatalf("configs = %d, want 1", len(cfg.LambdaFunctionConfigurations))
	}
	lc := cfg.LambdaFunctionConfigurations[0]
	if lc.ID != "s3-object-created" {
		t.Fatalf("id = %q", lc.ID)
	}
	if lc.LambdaFunctionArn != "arn:aws:lambda:us-east-1:000000000000:function:evt-fn" {
		t.Fatalf("arn = %q", lc.LambdaFunctionArn)
	}
	if lc.FilterPrefix != "in/" {
		t.Fatalf("prefix = %q", lc.FilterPrefix)
	}
}

func TestParseNotificationConfigurationJSON_Lambda(t *testing.T) {
	t.Parallel()

	body := []byte(`{
  "LambdaFunctionConfigurations": [{
    "Id": "verify-cfg",
    "LambdaFunctionArn": "arn:aws:lambda:us-east-1:000000000000:function:evt-fn",
    "Events": ["s3:ObjectCreated:*"]
  }]
}`)

	cfg, err := parseNotificationConfigurationJSON(body)
	if err != nil {
		t.Fatalf("parseNotificationConfigurationJSON: %v", err)
	}
	if len(cfg.LambdaFunctionConfigurations) != 1 {
		t.Fatalf("configs = %d, want 1", len(cfg.LambdaFunctionConfigurations))
	}
	lc := cfg.LambdaFunctionConfigurations[0]
	if lc.ID != "verify-cfg" || lc.LambdaFunctionArn != "arn:aws:lambda:us-east-1:000000000000:function:evt-fn" {
		t.Fatalf("lambda cfg = %+v", lc)
	}
}

func TestParseNotificationConfigurationXML_TopicConfiguration(t *testing.T) {
	t.Parallel()

	body := []byte(`<NotificationConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <TopicConfiguration>
    <Id>s3-to-sns</Id>
    <Topic>arn:aws:sns:us-east-1:000000000000:uploads</Topic>
    <Event>s3:ObjectCreated:Put</Event>
  </TopicConfiguration>
</NotificationConfiguration>`)

	cfg, err := parseNotificationConfigurationXML(body)
	if err != nil {
		t.Fatalf("parseNotificationConfigurationXML: %v", err)
	}
	if len(cfg.TopicConfigurations) != 1 {
		t.Fatalf("topics = %d, want 1", len(cfg.TopicConfigurations))
	}
	tc := cfg.TopicConfigurations[0]
	if tc.TopicArn != "arn:aws:sns:us-east-1:000000000000:uploads" {
		t.Fatalf("topic = %q", tc.TopicArn)
	}
}
