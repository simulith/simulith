package ec2

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/state"
)

const testOpenSSHPub = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWiVhczylmTWs simulith-test"

func TestImportKeyPair_describe_delete(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	material := base64.StdEncoding.EncodeToString([]byte(testOpenSSHPub))

	ec2OK(t, h, "ImportKeyPair", url.Values{
		"KeyName":            {"dev-key"},
		"PublicKeyMaterial":  {material},
	})
	recDesc := ec2OK(t, h, "DescribeKeyPairs", url.Values{"KeyName.1": {"dev-key"}})
	if !strings.Contains(recDesc.Body.String(), "dev-key") || !strings.Contains(recDesc.Body.String(), "keyFingerprint") {
		t.Fatalf("DescribeKeyPairs: %s", recDesc.Body.String())
	}
	ec2OK(t, h, "DeleteKeyPair", url.Values{"KeyName": {"dev-key"}})
	recEmpty := ec2OK(t, h, "DescribeKeyPairs", url.Values{})
	if strings.Contains(recEmpty.Body.String(), "dev-key") {
		t.Fatalf("expected no key pairs: %s", recEmpty.Body.String())
	}
}

func TestRunInstances_requires_key_when_keyname_set(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), ec2Op("RunInstances"), url.Values{
		"ImageId": {"ami-test"}, "MinCount": {"1"}, "MaxCount": {"1"},
		"KeyName": {"missing-key"},
	})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "InvalidKeyPair.NotFound") {
		t.Fatalf("RunInstances status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRunInstances_passes_key_and_userdata_to_sidecar(t *testing.T) {
	t.Parallel()
	mock := &MockSidecar{NextHostPort: 18122}
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h := NewHandler(store, "us-east-1", "000000000000", mock)
	material := base64.StdEncoding.EncodeToString([]byte(testOpenSSHPub))
	ec2OK(t, h, "ImportKeyPair", url.Values{
		"KeyName": {"kp1"}, "PublicKeyMaterial": {material},
	})
	ud := base64.StdEncoding.EncodeToString([]byte("touch /tmp/simulith-user-data-ok"))
	ec2OK(t, h, "RunInstances", url.Values{
		"ImageId": {"ami-test"}, "MinCount": {"1"}, "MaxCount": {"1"},
		"KeyName": {"kp1"}, "UserData": {ud},
	})
	if len(mock.Started) != 1 {
		t.Fatalf("expected one sidecar start, got %d", len(mock.Started))
	}
	if mock.Started[0].PublicKey != testOpenSSHPub {
		t.Fatalf("public key not passed: %q", mock.Started[0].PublicKey)
	}
	if !strings.Contains(mock.Started[0].UserData, "simulith-user-data-ok") {
		t.Fatalf("user-data not passed: %q", mock.Started[0].UserData)
	}
}