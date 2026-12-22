package acm

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testHandler(t *testing.T) *Handler {
	t.Helper()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return NewHandler(store, "us-east-1", "123456789012")
}

func TestACM_requestDescribeList(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "RequestCertificate", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	body := `{"DomainName":"app.example.com","SubjectAlternativeNames":["www.app.example.com"],"ValidationMethod":"DNS"}`
	h.ServeOperation(rec, op, []byte(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("RequestCertificate status=%d body=%s", rec.Code, rec.Body.String())
	}
	var requested struct {
		CertificateArn string `json:"CertificateArn"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &requested); err != nil {
		t.Fatalf("decode request: %v", err)
	}
	if requested.CertificateArn == "" {
		t.Fatal("missing certificate arn")
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeCertificate", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(descRec, descOp, []byte(`{"CertificateArn":"`+requested.CertificateArn+`"}`))
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeCertificate status=%d body=%s", descRec.Code, descRec.Body.String())
	}
	var described struct {
		Certificate struct {
			Status                   string `json:"Status"`
			DomainName               string `json:"DomainName"`
			CertificateKeyPairOrigin string `json:"CertificateKeyPairOrigin"`
			DomainValidationOptions []struct {
				DomainName       string `json:"DomainName"`
				ValidationMethod string `json:"ValidationMethod"`
				ResourceRecord struct {
					Name  string `json:"Name"`
					Type  string `json:"Type"`
					Value string `json:"Value"`
				} `json:"ResourceRecord"`
			} `json:"DomainValidationOptions"`
		} `json:"Certificate"`
	}
	if err := json.Unmarshal(descRec.Body.Bytes(), &described); err != nil {
		t.Fatalf("decode describe: %v", err)
	}
	if described.Certificate.Status != statusIssued {
		t.Fatalf("expected ISSUED after describe stub, got %q", described.Certificate.Status)
	}
	if described.Certificate.DomainName != "app.example.com" {
		t.Fatalf("unexpected domain: %q", described.Certificate.DomainName)
	}
	if described.Certificate.CertificateKeyPairOrigin != "AWS_MANAGED" {
		t.Fatalf("expected CertificateKeyPairOrigin AWS_MANAGED, got %q", described.Certificate.CertificateKeyPairOrigin)
	}
	if len(described.Certificate.DomainValidationOptions) != 2 {
		t.Fatalf("expected 2 validation options, got %d", len(described.Certificate.DomainValidationOptions))
	}
	for _, opt := range described.Certificate.DomainValidationOptions {
		if opt.ValidationMethod != "DNS" {
			t.Fatalf("expected ValidationMethod DNS on option, got %q", opt.ValidationMethod)
		}
	}

	listRec := httptest.NewRecorder()
	listOp := contracts.Operation{Name: "ListCertificates", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(listRec, listOp, []byte(`{}`))
	if listRec.Code != http.StatusOK {
		t.Fatalf("ListCertificates status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	var listed struct {
		CertificateSummaryList []struct {
			CertificateArn string `json:"CertificateArn"`
			Status         string `json:"Status"`
		} `json:"CertificateSummaryList"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listed.CertificateSummaryList) != 1 {
		t.Fatalf("expected 1 certificate, got %d", len(listed.CertificateSummaryList))
	}
	if listed.CertificateSummaryList[0].Status != statusIssued {
		t.Fatalf("list status=%q", listed.CertificateSummaryList[0].Status)
	}
}

func TestACM_clientTokenIdempotency(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "RequestCertificate", Protocol: contracts.JSONProtocol11}
	body := `{"DomainName":"idempotent.example.com","ClientToken":"token-abc","ValidationMethod":"DNS"}`

	rec1 := httptest.NewRecorder()
	h.ServeOperation(rec1, op, []byte(body))
	if rec1.Code != http.StatusOK {
		t.Fatalf("first request status=%d", rec1.Code)
	}
	var first struct {
		CertificateArn string `json:"CertificateArn"`
	}
	if err := json.Unmarshal(rec1.Body.Bytes(), &first); err != nil {
		t.Fatalf("decode first: %v", err)
	}

	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, op, []byte(body))
	if rec2.Code != http.StatusOK {
		t.Fatalf("second request status=%d", rec2.Code)
	}
	var second struct {
		CertificateArn string `json:"CertificateArn"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &second); err != nil {
		t.Fatalf("decode second: %v", err)
	}
	if first.CertificateArn != second.CertificateArn {
		t.Fatalf("idempotency mismatch: %q vs %q", first.CertificateArn, second.CertificateArn)
	}

	rec3 := httptest.NewRecorder()
	sdkBody := `{"DomainName":"sdk-idempotent.example.com","IdempotencyToken":"token-sdk","ValidationMethod":"DNS"}`
	h.ServeOperation(rec3, op, []byte(sdkBody))
	if rec3.Code != http.StatusOK {
		t.Fatalf("sdk token request status=%d", rec3.Code)
	}
	rec4 := httptest.NewRecorder()
	h.ServeOperation(rec4, op, []byte(sdkBody))
	if rec4.Code != http.StatusOK {
		t.Fatalf("sdk token repeat status=%d", rec4.Code)
	}
	var sdkFirst, sdkSecond struct {
		CertificateArn string `json:"CertificateArn"`
	}
	if err := json.Unmarshal(rec3.Body.Bytes(), &sdkFirst); err != nil {
		t.Fatalf("decode sdk first: %v", err)
	}
	if err := json.Unmarshal(rec4.Body.Bytes(), &sdkSecond); err != nil {
		t.Fatalf("decode sdk second: %v", err)
	}
	if sdkFirst.CertificateArn != sdkSecond.CertificateArn {
		t.Fatalf("sdk idempotency mismatch")
	}
}

func TestACM_deleteCertificate(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "RequestCertificate", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(rec, op, []byte(`{"DomainName":"delete.example.com","ValidationMethod":"DNS"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("request status=%d", rec.Code)
	}
	var requested struct {
		CertificateArn string `json:"CertificateArn"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &requested); err != nil {
		t.Fatalf("decode request: %v", err)
	}

	delRec := httptest.NewRecorder()
	delOp := contracts.Operation{Name: "DeleteCertificate", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(delRec, delOp, []byte(`{"CertificateArn":"`+requested.CertificateArn+`"}`))
	if delRec.Code != http.StatusOK {
		t.Fatalf("DeleteCertificate status=%d body=%s", delRec.Code, delRec.Body.String())
	}

	listRec := httptest.NewRecorder()
	h.ServeOperation(listRec, contracts.Operation{Name: "ListCertificates", Protocol: contracts.JSONProtocol11}, []byte(`{}`))
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status=%d", listRec.Code)
	}
	var listed struct {
		CertificateSummaryList []any `json:"CertificateSummaryList"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listed.CertificateSummaryList) != 0 {
		t.Fatalf("expected empty list after delete, got %d", len(listed.CertificateSummaryList))
	}
}

func TestACM_describeNotFound(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "DescribeCertificate", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(rec, op, []byte(`{"CertificateArn":"arn:aws:acm:us-east-1:123456789012:certificate/missing"}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestACM_clearACM(t *testing.T) {
	t.Parallel()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h := NewHandler(store, "us-east-1", "123456789012")

	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: "RequestCertificate", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(rec, op, []byte(`{"DomainName":"clear.example.com","ValidationMethod":"DNS"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("request status=%d", rec.Code)
	}
	if err := store.ClearACM(t.Context()); err != nil {
		t.Fatalf("ClearACM: %v", err)
	}
	listRec := httptest.NewRecorder()
	h.ServeOperation(listRec, contracts.Operation{Name: "ListCertificates", Protocol: contracts.JSONProtocol11}, []byte(`{}`))
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status=%d", listRec.Code)
	}
	var listed struct {
		CertificateSummaryList []any `json:"CertificateSummaryList"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listed.CertificateSummaryList) != 0 {
		t.Fatalf("expected empty list after clear, got %d", len(listed.CertificateSummaryList))
	}
}
