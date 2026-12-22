package ses

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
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
	return NewHandler(store, "us-east-1", "000000000000")
}

func TestIdentity_template_sendTemplatedEmail(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := func(name string) contracts.QueryOperation {
		return contracts.QueryOperation{Name: name, EndpointPrefix: "ses", APIVersion: contracts.SESAPIVersion}
	}

	rec := httptest.NewRecorder()
	vals := url.Values{"EmailAddress": {"otp@example.com"}}
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), op("VerifyEmailIdentity"), vals)
	if rec.Code != http.StatusOK {
		t.Fatalf("VerifyEmailIdentity status=%d body=%s", rec.Code, rec.Body.String())
	}

	tmpl := url.Values{
		"Template.TemplateName": {"otp"},
		"Template.SubjectPart":  {"Your code {{code}}"},
		"Template.TextPart":     {"Code: {{code}}"},
		"Template.HtmlPart":     {"<p>{{code}}</p>"},
	}
	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, httptest.NewRequest(http.MethodPost, "/", nil), op("CreateTemplate"), tmpl)
	if rec2.Code != http.StatusOK {
		t.Fatalf("CreateTemplate status=%d body=%s", rec2.Code, rec2.Body.String())
	}

	send := url.Values{
		"Source":                         {"otp@example.com"},
		"Template":                       {"otp"},
		"TemplateData":                   {`{"code":"123456"}`},
		"Destination.ToAddresses.member.1": {"user@example.com"},
	}
	rec3 := httptest.NewRecorder()
	h.ServeOperation(rec3, httptest.NewRequest(http.MethodPost, "/", nil), op("SendTemplatedEmail"), send)
	if rec3.Code != http.StatusOK {
		t.Fatalf("SendTemplatedEmail status=%d body=%s", rec3.Code, rec3.Body.String())
	}
	var envelope struct {
		Result struct {
			MessageID string `xml:"MessageId"`
		} `xml:"SendTemplatedEmailResult"`
	}
	if err := xml.Unmarshal(rec3.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec3.Body.String())
	}
	if envelope.Result.MessageID == "" {
		t.Fatalf("missing MessageId: %s", rec3.Body.String())
	}

	msgs, err := h.Store.ListOutboxMessages(t.Context(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 {
		t.Fatalf("outbox len=%d", len(msgs))
	}
	if msgs[0].Subject != "Your code 123456" || !strings.Contains(msgs[0].TextBody, "123456") {
		t.Fatalf("unexpected outbox: %+v", msgs[0])
	}
	if msgs[0].TemplateName != "otp" {
		t.Fatalf("template name: %s", msgs[0].TemplateName)
	}
}
