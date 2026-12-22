package compare_test

import (
	"testing"

	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

func TestEqualKMS_normalizesKeyPolicyAccountAndWhitespace(t *testing.T) {
	t.Parallel()

	aws := []byte(`{"Policy":"{\n  \"Version\": \"2012-10-17\",\n  \"Id\": \"key-default-1\",\n  \"Statement\": [{\"Sid\": \"Enable IAM User Permissions\", \"Effect\": \"Allow\", \"Principal\": {\"AWS\": \"arn:aws:iam::123456789012:root\"}, \"Action\": \"kms:*\", \"Resource\": \"*\"}]\n}", "PolicyName": "default"}`)
	sim := []byte(`{"PolicyName":"default","Policy":"{\"Id\":\"key-default-1\",\"Statement\":[{\"Action\":\"kms:*\",\"Effect\":\"Allow\",\"Principal\":{\"AWS\":\"arn:aws:iam::000000000000:root\"},\"Resource\":\"*\",\"Sid\":\"Enable IAM User Permissions\"}],\"Version\":\"2012-10-17\"}"}`)
	ok, diff := compare.EqualKMS(aws, sim)
	if !ok {
		t.Fatalf("expected equal after policy normalize, diff:\n%s", diff)
	}
}

func TestEqualKMS_policyExtraStatementDiffers(t *testing.T) {
	t.Parallel()

	aws := []byte(`{"Policy":"{\"Id\":\"key-default-1\",\"Statement\":[{\"Action\":\"kms:*\",\"Effect\":\"Allow\",\"Principal\":{\"AWS\":\"arn:aws:iam::000000000000:root\"},\"Resource\":\"*\",\"Sid\":\"Enable IAM User Permissions\"},{\"Sid\":\"Extra\",\"Effect\":\"Allow\",\"Action\":\"kms:DescribeKey\",\"Resource\":\"*\"}],\"Version\":\"2012-10-17\"}"}`)
	sim := []byte(`{"Policy":"{\"Id\":\"key-default-1\",\"Statement\":[{\"Action\":\"kms:*\",\"Effect\":\"Allow\",\"Principal\":{\"AWS\":\"arn:aws:iam::000000000000:root\"},\"Resource\":\"*\",\"Sid\":\"Enable IAM User Permissions\"}],\"Version\":\"2012-10-17\"}"}`)
	ok, _ := compare.EqualKMS(aws, sim)
	if ok {
		t.Fatal("expected extra statement to differ")
	}
}
