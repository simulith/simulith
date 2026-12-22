package cognito

import (
	"testing"
	"time"

	cognitosrp "github.com/alexrudd/cognito-srp/v4"
)

func TestSRPChallengeRoundTrip(t *testing.T) {
	poolID := "us-east-1_testsalt"
	poolName := "testsalt"
	userID := "alice"
	password := "Secret123!"

	csrp, err := cognitosrp.NewCognitoSRP(userID, password, poolID, "clientid", nil)
	if err != nil {
		t.Fatal(err)
	}
	params := csrp.GetAuthParams()
	challenge, session, err := newSRPChallenge(poolName, userID, password, params["SRP_A"])
	if err != nil {
		t.Fatal(err)
	}

	challengeParams := map[string]string{
		"USER_ID_FOR_SRP": userID,
		"SALT":            challenge.Salt,
		"SRP_B":           challenge.SRPB,
		"SECRET_BLOCK":    challenge.SecretBlock,
		"USERNAME":        userID,
	}
	responses, err := csrp.PasswordVerifierChallenge(challengeParams, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseSRPTimestamp(responses["TIMESTAMP"]); err != nil {
		t.Fatalf("timestamp parse: %v (%q)", err, responses["TIMESTAMP"])
	}
	if !verifySRPPasswordClaim(session, password, responses["TIMESTAMP"], responses["PASSWORD_CLAIM_SIGNATURE"]) {
		t.Fatal("signature verification failed")
	}
}

func TestParseSRPTimestamp_amazonCognitoIdentityJSFormat(t *testing.T) {
	t.Parallel()
	ts := "Wed Sep 9 15:04:05 UTC 2026"
	parsed, err := parseSRPTimestamp(ts)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.UTC().Hour() != 15 || parsed.UTC().Minute() != 4 {
		t.Fatalf("unexpected time: %v", parsed.UTC())
	}
}
