package compare

// CognitoIgnoreKeys are stripped for Cognito IdP parity comparison.
var CognitoIgnoreKeys = []string{
	"Id",
	"UserPoolId",
	"ClientId",
	"Arn",
	"CreationDate",
	"LastModifiedDate",
	"EstimatedNumberOfUsers",
	"AccessToken",
	"IdToken",
	"RefreshToken",
	"ExpiresIn",
	"TokenType",
	"NewDeviceMetadata",
	"Session",
	"Metadata",
	"UserPoolTags",
	"Domain",
	"CustomDomain",
	"Status",
	"SchemaAttributes",
	"AutoVerifiedAttributes",
	"AliasAttributes",
	"UsernameAttributes",
	"MfaConfiguration",
	"DeviceConfiguration",
	"EmailConfiguration",
	"SmsConfiguration",
	"SmsAuthenticationMessage",
	"EmailVerificationMessage",
	"EmailVerificationSubject",
	"VerificationMessageTemplate",
	"SmsVerificationMessage",
	"AdminCreateUserConfig",
	"UserPoolAddOns",
	"UsernameConfiguration",
	"AccountRecoverySetting",
	"Policies",
	"LambdaConfig",
	"UserAttributeUpdateSettings",
	"DeletionProtection",
	"UserPoolTier",
}

// NormalizeCognito prepares Cognito SDK JSON for parity comparison.
func NormalizeCognito(data []byte) ([]byte, error) {
	keys := append(append([]string{}, DefaultIgnoreKeys...), CognitoIgnoreKeys...)
	stripped, err := StripKeys(data, keys...)
	if err != nil {
		return nil, err
	}
	return pruneNulls(stripped)
}

// EqualCognito compares normalized Cognito JSON blobs.
func EqualCognito(a, b []byte) (bool, string) {
	ok, diff, _ := EqualCognitoWithDetail(a, b)
	return ok, diff
}

// EqualCognitoWithDetail compares normalized Cognito JSON and returns the first field diff.
func EqualCognitoWithDetail(a, b []byte) (bool, string, *FieldDiff) {
	na, err := NormalizeCognito(a)
	if err != nil {
		return false, err.Error(), nil
	}
	nb, err := NormalizeCognito(b)
	if err != nil {
		return false, err.Error(), nil
	}
	return equalNormalized(na, nb)
}
