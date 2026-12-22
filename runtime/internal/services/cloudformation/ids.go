package cloudformation

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
)

func newStackID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return strings.ToUpper(hex.EncodeToString(b)), nil
}

func stackARN(region, accountID, stackName, stackID string) string {
	return fmt.Sprintf("arn:aws:cloudformation:%s:%s:stack/%s/%s", region, accountID, stackName, stackID)
}

func newEventID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return strings.ToUpper(hex.EncodeToString(b)), nil
}

func newIAMRoleID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "AROA" + strings.ToUpper(hex.EncodeToString(b)), nil
}

func iamRoleARN(accountID, path, name string) string {
	path = normalizeIAMPath(path)
	suffix := strings.Trim(path, "/")
	if suffix == "" {
		return fmt.Sprintf("arn:aws:iam::%s:role/%s", accountID, name)
	}
	return fmt.Sprintf("arn:aws:iam::%s:role/%s/%s", accountID, suffix, name)
}

func normalizeIAMPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if !strings.HasSuffix(path, "/") {
		path += "/"
	}
	return path
}

func lambdaFunctionARN(region, accountID, name string) string {
	return fmt.Sprintf("arn:aws:lambda:%s:%s:function:%s", region, accountID, name)
}

func newLambdaRevisionID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func s3BucketARN(name string) string {
	return fmt.Sprintf("arn:aws:s3:::%s", name)
}

func s3BucketDomainName(name string) string {
	return fmt.Sprintf("%s.s3.amazonaws.com", name)
}

func s3BucketRegionalDomainName(name, region string) string {
	return fmt.Sprintf("%s.s3.%s.amazonaws.com", name, region)
}
