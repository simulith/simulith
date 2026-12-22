package cloudformation

import (
	"strings"
	"testing"
)

func TestParseTemplateYAMLShortTags(t *testing.T) {
	t.Parallel()
	body := `
AWSTemplateFormatVersion: "2010-09-09"
Parameters:
  Stage:
    Type: String
    Default: dev
Conditions:
  IncludeExtra: !Equals [!Ref Stage, "prod"]
Resources:
  AppBucket:
    Type: AWS::S3::Bucket
    Properties:
      BucketName: !Ref Stage
  AppRole:
    Type: AWS::IAM::Role
    Properties:
      Role:
        Fn::GetAtt:
          - AppBucket
          - Arn
  Meta:
    Type: AWS::CDK::Metadata
    Condition: IncludeExtra
`
	tmpl, err := ParseTemplate(body)
	if err != nil {
		t.Fatalf("ParseTemplate: %v", err)
	}
	if tmpl.Parameters[0].Key != "Stage" || tmpl.Parameters[0].Default != "dev" {
		t.Fatalf("parameters: %+v", tmpl.Parameters)
	}
	bucket := tmpl.Resources["AppBucket"]
	ref, _ := bucket.Properties["BucketName"].(map[string]any)
	if ref["Ref"] != "Stage" {
		t.Fatalf("BucketName: %#v", bucket.Properties["BucketName"])
	}
	role := tmpl.Resources["AppRole"]
	getAtt, _ := role.Properties["Role"].(map[string]any)
	att, _ := getAtt["Fn::GetAtt"].([]any)
	if len(att) != 2 || att[0] != "AppBucket" || att[1] != "Arn" {
		t.Fatalf("GetAtt: %#v", getAtt)
	}
	if tmpl.Resources["Meta"].Condition != "IncludeExtra" {
		t.Fatalf("condition: %+v", tmpl.Resources["Meta"])
	}
	if _, ok := tmpl.Conditions["IncludeExtra"]; !ok {
		t.Fatal("missing condition")
	}
}

func TestParseTemplateGetAttShortTag(t *testing.T) {
	t.Parallel()
	body := "Resources:\n  Fn:\n    Type: AWS::Lambda::Function\n    Properties:\n      Role: !GetAtt AppRole.Arn\n"
	tmpl, err := ParseTemplate(body)
	if err != nil {
		t.Fatalf("ParseTemplate: %v", err)
	}
	role, _ := tmpl.Resources["Fn"].Properties["Role"].(map[string]any)
	if role["Fn::GetAtt"] != "AppRole.Arn" {
		t.Fatalf("Role: %#v", role)
	}
}

func TestEvalIfOmitsNoValue(t *testing.T) {
	t.Parallel()
	c := &EvalContext{
		Parameters: map[string]string{"Stage": "dev"},
		Conditions: map[string]any{
			"IncludeExtra": map[string]any{
				"Fn::Equals": []any{
					map[string]any{"Ref": "Stage"},
					"prod",
				},
			},
		},
	}
	got, err := c.evaluateMap(map[string]any{
		"STAGE": map[string]any{
			"Fn::If": []any{
				"IncludeExtra",
				map[string]any{"Ref": "Stage"},
				map[string]any{"Ref": "AWS::NoValue"},
			},
		},
	})
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if _, ok := got["STAGE"]; ok {
		t.Fatalf("expected omitted STAGE, got %#v", got)
	}
}

func TestParseTemplateRejectsNonObject(t *testing.T) {
	t.Parallel()
	if _, err := ParseTemplate("not-json"); err == nil || !strings.Contains(err.Error(), "invalid template JSON") {
		t.Fatalf("err=%v", err)
	}
}
