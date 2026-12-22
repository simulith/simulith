package iam

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestListRoles_returnsCreatedRoles(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	assumeDoc := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"lambda.amazonaws.com"},"Action":"sts:AssumeRole"}]}`
	for _, name := range []string{"alpha-role", "beta-role"} {
		rec := httptest.NewRecorder()
		h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("CreateRole"), url.Values{
			"RoleName":                 {name},
			"AssumeRolePolicyDocument": {assumeDoc},
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("CreateRole %s status=%d", name, rec.Code)
		}
	}

	listRec := httptest.NewRecorder()
	h.ServeOperation(listRec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("ListRoles"), url.Values{})
	if listRec.Code != http.StatusOK {
		t.Fatalf("ListRoles status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	body := listRec.Body.String()
	if !strings.Contains(body, "alpha-role") || !strings.Contains(body, "beta-role") {
		t.Fatalf("ListRoles body=%s", body)
	}
	if strings.Contains(body, "<IsTruncated>true</IsTruncated>") {
		t.Fatalf("expected not truncated: %s", body)
	}
}
