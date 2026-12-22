package ec2

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// GenerateID returns a random identifier with the given prefix (e.g. lt-, igw-).
func GenerateID(prefix string) (string, error) {
	return newEC2ID(prefix)
}

func newEC2ID(prefix string) (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b), nil
}

func newAssociationID() (string, error) {
	id, err := newEC2ID("rtbassoc-")
	if err != nil {
		return "", err
	}
	return id, nil
}

func newRuleID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("rule id: %w", err)
	}
	return "sgr-" + hex.EncodeToString(b), nil
}
