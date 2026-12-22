package iam

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
)

func roleARN(accountID, path, name string) string {
	path = normalizePath(path)
	suffix := strings.Trim(path, "/")
	if suffix == "" {
		return fmt.Sprintf("arn:aws:iam::%s:role/%s", accountID, name)
	}
	return fmt.Sprintf("arn:aws:iam::%s:role/%s/%s", accountID, suffix, name)
}

func policyARN(accountID, path, name string) string {
	path = normalizePath(path)
	suffix := strings.Trim(path, "/")
	if suffix == "" {
		return fmt.Sprintf("arn:aws:iam::%s:policy/%s", accountID, name)
	}
	return fmt.Sprintf("arn:aws:iam::%s:policy/%s/%s", accountID, suffix, name)
}

func normalizePath(path string) string {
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

func newRoleID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "AROA" + strings.ToUpper(hex.EncodeToString(b)), nil
}

func newPolicyID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "ANPA" + strings.ToUpper(hex.EncodeToString(b)), nil
}

func policyNameFromARN(arn string) string {
	// arn:aws:iam::account:policy/name or ...:policy/path/part/name
	const marker = ":policy/"
	i := strings.LastIndex(arn, marker)
	if i < 0 {
		return ""
	}
	rest := arn[i+len(marker):]
	if j := strings.LastIndex(rest, "/"); j >= 0 {
		return rest[j+1:]
	}
	return rest
}
