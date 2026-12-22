package rds

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
)

func subnetGroupARN(region, accountID, name string) string {
	return fmt.Sprintf("arn:aws:rds:%s:%s:subgrp:%s", region, accountID, name)
}

func parameterGroupARN(region, accountID, name string) string {
	return fmt.Sprintf("arn:aws:rds:%s:%s:pg:%s", region, accountID, name)
}

func instanceARN(region, accountID, identifier string) string {
	return fmt.Sprintf("arn:aws:rds:%s:%s:db:%s", region, accountID, identifier)
}

func proxyARN(region, accountID, name string) string {
	return fmt.Sprintf("arn:aws:rds:%s:%s:db-proxy:%s", region, accountID, name)
}

func defaultTargetGroupName(proxyName string) string {
	return proxyName + "/default"
}

func dbiResourceID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "db-" + strings.ToUpper(hex.EncodeToString(b)), nil
}

func dockerContainerName(identifier string) string {
	return DockerContainerName(identifier)
}

// DockerContainerName returns the local sidecar container name for a DB instance identifier.
func DockerContainerName(identifier string) string {
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		default:
			return '-'
		}
	}, identifier)
	return "simulith-rds-" + strings.Trim(safe, "-")
}
