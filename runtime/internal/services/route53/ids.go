package route53

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
)

func newZoneID() string {
	var b [7]byte
	_, _ = rand.Read(b[:])
	return "Z" + strings.ToUpper(hex.EncodeToString(b[:]))
}

func newChangeID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "/change/C" + strings.ToUpper(hex.EncodeToString(b[:]))
}

func hostedZoneARN(region, accountID, zoneID string) string {
	id := strings.TrimPrefix(zoneID, "/hostedzone/")
	return fmt.Sprintf("arn:aws:route53::%s:hostedzone/%s", accountID, id)
}

func normalizeZoneName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if !strings.HasSuffix(name, ".") {
		name += "."
	}
	return name
}

func normalizeRecordName(name, zoneName string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if strings.HasSuffix(name, ".") {
		return name
	}
	zoneName = normalizeZoneName(zoneName)
	if zoneName != "" && !strings.Contains(name, ".") {
		return name + "." + zoneName
	}
	if !strings.HasSuffix(name, ".") {
		name += "."
	}
	return name
}

func normalizeZoneID(zoneID string) string {
	return strings.TrimPrefix(strings.TrimSpace(zoneID), "/hostedzone/")
}

func normalizeChangeID(changeID string) string {
	id := strings.TrimSpace(changeID)
	id = strings.TrimPrefix(id, "/change/")
	if id == "" {
		return ""
	}
	if !strings.HasPrefix(id, "C") {
		id = "C" + id
	}
	return "/change/" + id
}

var defaultDelegationNameServers = []string{
	"ns-1.awsdns-01.com.",
	"ns-2.awsdns-02.co.uk.",
	"ns-3.awsdns-03.net.",
	"ns-4.awsdns-04.org.",
}
