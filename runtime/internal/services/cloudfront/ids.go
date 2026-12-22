package cloudfront

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

const cloudFrontHostedZoneID = "Z2FDTNDATAQYW2"

func newResourceID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "E" + hex.EncodeToString(b)[:13]
}

func newDistributionDomainName() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("d%s.cloudfront.net", hex.EncodeToString(b))
}

func newETag(distID string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("E%s-%s", distID, hex.EncodeToString(b))
}

func distributionARN(accountID, distributionID string) string {
	return fmt.Sprintf("arn:aws:cloudfront::%s:distribution/%s", accountID, distributionID)
}
