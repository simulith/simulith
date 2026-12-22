package protocol

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
)

func TestGetCallerIdentity_stub(t *testing.T) {
	t.Parallel()

	h, err := NewAWSQueryHandler(nil, config.Auth{ValidateSignatures: false}, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("NewAWSQueryHandler: %v", err)
	}

	body := "Action=GetCallerIdentity&Version=2011-06-15"
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	got := rec.Body.String()
	for _, want := range []string{
		"GetCallerIdentityResponse",
		"<Account>000000000000</Account>",
		"arn:aws:iam::000000000000:user/simulith",
		"sts.amazonaws.com/doc/2011-06-15",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
}
