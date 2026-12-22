package iam

import (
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
	return NewHandler(store, "us-east-1", "123456789012")
}

func iamOp(name string) contracts.QueryOperation {
	return contracts.QueryOperation{Name: name, EndpointPrefix: "iam", APIVersion: contracts.IAMAPIVersion}
}

func TestProxydbRolePolicyLifecycle(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	assumeDoc := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"rds.amazonaws.com"},"Action":"sts:AssumeRole"}]}`
	createRole := url.Values{
		"RoleName":                 {"demoapp-dev-rds-proxy-role"},
		"AssumeRolePolicyDocument": {assumeDoc},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("CreateRole"), createRole)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateRole status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "demoapp-dev-rds-proxy-role") {
		t.Fatalf("CreateRole missing role name: %s", rec.Body.String())
	}

	policyDoc := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":["secretsmanager:GetSecretValue"],"Resource":["arn:aws:secretsmanager:us-east-1:123456789012:secret:demo"]}]}`
	createPolicy := url.Values{
		"PolicyName":     {"demoapp-dev-rds-proxy-policy"},
		"PolicyDocument": {policyDoc},
	}
	rec2 := httptest.NewRecorder()
	h.ServeOperation(rec2, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("CreatePolicy"), createPolicy)
	if rec2.Code != http.StatusOK {
		t.Fatalf("CreatePolicy status=%d body=%s", rec2.Code, rec2.Body.String())
	}
	if !strings.Contains(rec2.Body.String(), "arn:aws:iam::123456789012:policy/demoapp-dev-rds-proxy-policy") {
		t.Fatalf("CreatePolicy missing arn: %s", rec2.Body.String())
	}

	policyARN := "arn:aws:iam::123456789012:policy/demoapp-dev-rds-proxy-policy"
	attach := url.Values{
		"RoleName":  {"demoapp-dev-rds-proxy-role"},
		"PolicyArn": {policyARN},
	}
	rec3 := httptest.NewRecorder()
	h.ServeOperation(rec3, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("AttachRolePolicy"), attach)
	if rec3.Code != http.StatusOK {
		t.Fatalf("AttachRolePolicy status=%d body=%s", rec3.Code, rec3.Body.String())
	}

	rec4 := httptest.NewRecorder()
	h.ServeOperation(rec4, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("GetRole"), url.Values{"RoleName": {"demoapp-dev-rds-proxy-role"}})
	if rec4.Code != http.StatusOK {
		t.Fatalf("GetRole status=%d body=%s", rec4.Code, rec4.Body.String())
	}

	rec5 := httptest.NewRecorder()
	h.ServeOperation(rec5, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("ListAttachedRolePolicies"), url.Values{"RoleName": {"demoapp-dev-rds-proxy-role"}})
	if rec5.Code != http.StatusOK || !strings.Contains(rec5.Body.String(), policyARN) {
		t.Fatalf("ListAttachedRolePolicies status=%d body=%s", rec5.Code, rec5.Body.String())
	}

	ver := httptest.NewRecorder()
	h.ServeOperation(ver, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("GetPolicyVersion"), url.Values{
		"PolicyArn": {policyARN},
		"VersionId": {"v1"},
	})
	if ver.Code != http.StatusOK || !strings.Contains(ver.Body.String(), "<GetPolicyVersionResult>") ||
		!strings.Contains(ver.Body.String(), "secretsmanager:GetSecretValue") ||
		!strings.Contains(ver.Body.String(), "<VersionId>v1</VersionId>") {
		t.Fatalf("GetPolicyVersion status=%d body=%s", ver.Code, ver.Body.String())
	}

	inline := httptest.NewRecorder()
	h.ServeOperation(inline, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("ListRolePolicies"), url.Values{"RoleName": {"demoapp-dev-rds-proxy-role"}})
	if inline.Code != http.StatusOK || !strings.Contains(inline.Body.String(), "<PolicyNames/>") {
		t.Fatalf("ListRolePolicies status=%d body=%s", inline.Code, inline.Body.String())
	}

	vers := httptest.NewRecorder()
	h.ServeOperation(vers, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("ListPolicyVersions"), url.Values{"PolicyArn": {policyARN}})
	if vers.Code != http.StatusOK || !strings.Contains(vers.Body.String(), "<ListPolicyVersionsResult>") ||
		!strings.Contains(vers.Body.String(), "<VersionId>v1</VersionId>") {
		t.Fatalf("ListPolicyVersions status=%d body=%s", vers.Code, vers.Body.String())
	}

	profiles := httptest.NewRecorder()
	h.ServeOperation(profiles, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("ListInstanceProfilesForRole"), url.Values{"RoleName": {"demoapp-dev-rds-proxy-role"}})
	if profiles.Code != http.StatusOK || !strings.Contains(profiles.Body.String(), "<InstanceProfiles/>") {
		t.Fatalf("ListInstanceProfilesForRole status=%d body=%s", profiles.Code, profiles.Body.String())
	}

	rec6 := httptest.NewRecorder()
	h.ServeOperation(rec6, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("DetachRolePolicy"), attach)
	if rec6.Code != http.StatusOK {
		t.Fatalf("DetachRolePolicy status=%d body=%s", rec6.Code, rec6.Body.String())
	}

	rec7 := httptest.NewRecorder()
	h.ServeOperation(rec7, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("DeletePolicy"), url.Values{"PolicyArn": {policyARN}})
	if rec7.Code != http.StatusOK {
		t.Fatalf("DeletePolicy status=%d body=%s", rec7.Code, rec7.Body.String())
	}

	rec8 := httptest.NewRecorder()
	h.ServeOperation(rec8, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("DeleteRole"), url.Values{"RoleName": {"demoapp-dev-rds-proxy-role"}})
	if rec8.Code != http.StatusOK {
		t.Fatalf("DeleteRole status=%d body=%s", rec8.Code, rec8.Body.String())
	}
}

func TestUpdateRoleMaxSessionDuration(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	assumeDoc := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"rds.amazonaws.com"},"Action":"sts:AssumeRole"}]}`
	createRole := url.Values{
		"RoleName":                 {"demoapp-dev-rds-proxy-role"},
		"AssumeRolePolicyDocument": {assumeDoc},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("CreateRole"), createRole)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateRole status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "<MaxSessionDuration>") {
		t.Fatalf("CreateRole should omit MaxSessionDuration: %s", rec.Body.String())
	}
	get := httptest.NewRecorder()
	h.ServeOperation(get, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("GetRole"), url.Values{"RoleName": {"demoapp-dev-rds-proxy-role"}})
	if get.Code != http.StatusOK || !strings.Contains(get.Body.String(), "<MaxSessionDuration>3600</MaxSessionDuration>") {
		t.Fatalf("GetRole status=%d body=%s", get.Code, get.Body.String())
	}

	update := url.Values{
		"RoleName":           {"demoapp-dev-rds-proxy-role"},
		"MaxSessionDuration": {"7200"},
	}
	upRec := httptest.NewRecorder()
	h.ServeOperation(upRec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("UpdateRole"), update)
	if upRec.Code != http.StatusOK || !strings.Contains(upRec.Body.String(), "<UpdateRoleResult>") ||
		!strings.Contains(upRec.Body.String(), "<MaxSessionDuration>7200</MaxSessionDuration>") {
		t.Fatalf("UpdateRole status=%d body=%s", upRec.Code, upRec.Body.String())
	}

	get = httptest.NewRecorder()
	h.ServeOperation(get, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("GetRole"), url.Values{"RoleName": {"demoapp-dev-rds-proxy-role"}})
	if get.Code != http.StatusOK || !strings.Contains(get.Body.String(), "<MaxSessionDuration>7200</MaxSessionDuration>") {
		t.Fatalf("GetRole after update status=%d body=%s", get.Code, get.Body.String())
	}

	del := httptest.NewRecorder()
	h.ServeOperation(del, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("DeleteRole"), url.Values{"RoleName": {"demoapp-dev-rds-proxy-role"}})
	if del.Code != http.StatusOK {
		t.Fatalf("DeleteRole status=%d body=%s", del.Code, del.Body.String())
	}
}

func TestLambdaInlineRolePolicyLifecycle(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	assumeDoc := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"lambda.amazonaws.com"},"Action":"sts:AssumeRole"}]}`
	createRole := url.Values{
		"RoleName":                 {"demoapp-dev-lambda-role"},
		"AssumeRolePolicyDocument": {assumeDoc},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("CreateRole"), createRole)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateRole status=%d body=%s", rec.Code, rec.Body.String())
	}

	policyDoc := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":["logs:CreateLogGroup","logs:CreateLogStream","logs:PutLogEvents"],"Resource":"*"}]}`
	put := url.Values{
		"RoleName":       {"demoapp-dev-lambda-role"},
		"PolicyName":     {"demoapp-dev-lambda-inline"},
		"PolicyDocument": {policyDoc},
	}
	putRec := httptest.NewRecorder()
	h.ServeOperation(putRec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("PutRolePolicy"), put)
	if putRec.Code != http.StatusOK || !strings.Contains(putRec.Body.String(), "<PutRolePolicyResult") {
		t.Fatalf("PutRolePolicy status=%d body=%s", putRec.Code, putRec.Body.String())
	}

	updatedDoc := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":["logs:PutLogEvents"],"Resource":"*"}]}`
	put["PolicyDocument"] = []string{updatedDoc}
	put2 := httptest.NewRecorder()
	h.ServeOperation(put2, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("PutRolePolicy"), put)
	if put2.Code != http.StatusOK {
		t.Fatalf("PutRolePolicy upsert status=%d body=%s", put2.Code, put2.Body.String())
	}

	get := httptest.NewRecorder()
	h.ServeOperation(get, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("GetRolePolicy"), url.Values{
		"RoleName":   {"demoapp-dev-lambda-role"},
		"PolicyName": {"demoapp-dev-lambda-inline"},
	})
	if get.Code != http.StatusOK ||
		!strings.Contains(get.Body.String(), "<PolicyName>demoapp-dev-lambda-inline</PolicyName>") ||
		!strings.Contains(get.Body.String(), "%22logs%3APutLogEvents%22") {
		t.Fatalf("GetRolePolicy status=%d body=%s", get.Code, get.Body.String())
	}

	list := httptest.NewRecorder()
	h.ServeOperation(list, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("ListRolePolicies"), url.Values{"RoleName": {"demoapp-dev-lambda-role"}})
	if list.Code != http.StatusOK ||
		!strings.Contains(list.Body.String(), "<member>demoapp-dev-lambda-inline</member>") {
		t.Fatalf("ListRolePolicies status=%d body=%s", list.Code, list.Body.String())
	}

	missing := httptest.NewRecorder()
	h.ServeOperation(missing, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("GetRolePolicy"), url.Values{
		"RoleName":   {"demoapp-dev-lambda-role"},
		"PolicyName": {"does-not-exist"},
	})
	if missing.Code == http.StatusOK || !strings.Contains(missing.Body.String(), "NoSuchEntity") {
		t.Fatalf("GetRolePolicy missing status=%d body=%s", missing.Code, missing.Body.String())
	}

	conflict := httptest.NewRecorder()
	h.ServeOperation(conflict, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("DeleteRole"), url.Values{"RoleName": {"demoapp-dev-lambda-role"}})
	if conflict.Code == http.StatusOK || !strings.Contains(conflict.Body.String(), "DeleteConflict") {
		t.Fatalf("DeleteRole with inline status=%d body=%s", conflict.Code, conflict.Body.String())
	}

	delPol := httptest.NewRecorder()
	h.ServeOperation(delPol, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("DeleteRolePolicy"), url.Values{
		"RoleName":   {"demoapp-dev-lambda-role"},
		"PolicyName": {"demoapp-dev-lambda-inline"},
	})
	if delPol.Code != http.StatusOK {
		t.Fatalf("DeleteRolePolicy status=%d body=%s", delPol.Code, delPol.Body.String())
	}

	empty := httptest.NewRecorder()
	h.ServeOperation(empty, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("ListRolePolicies"), url.Values{"RoleName": {"demoapp-dev-lambda-role"}})
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), "<PolicyNames/>") {
		t.Fatalf("ListRolePolicies empty status=%d body=%s", empty.Code, empty.Body.String())
	}

	delRole := httptest.NewRecorder()
	h.ServeOperation(delRole, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("DeleteRole"), url.Values{"RoleName": {"demoapp-dev-lambda-role"}})
	if delRole.Code != http.StatusOK {
		t.Fatalf("DeleteRole status=%d body=%s", delRole.Code, delRole.Body.String())
	}
}

func TestTagRoleLifecycle(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	assumeDoc := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"rds.amazonaws.com"},"Action":"sts:AssumeRole"}]}`
	roleName := "demoapp-dev-rds-proxy-role"
	createRole := url.Values{
		"RoleName":                 {roleName},
		"AssumeRolePolicyDocument": {assumeDoc},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("CreateRole"), createRole)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateRole status=%d body=%s", rec.Code, rec.Body.String())
	}

	tag := url.Values{
		"RoleName":            {roleName},
		"Tags.member.1.Key":   {"Environment"},
		"Tags.member.1.Value": {"dev"},
		"Tags.member.2.Key":   {"terraform-aws-modules"},
		"Tags.member.2.Value": {"rds-proxy"},
	}
	tagRec := httptest.NewRecorder()
	h.ServeOperation(tagRec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("TagRole"), tag)
	if tagRec.Code != http.StatusOK || !strings.Contains(tagRec.Body.String(), "<TagRoleResult/>") {
		t.Fatalf("TagRole status=%d body=%s", tagRec.Code, tagRec.Body.String())
	}

	listRec := httptest.NewRecorder()
	h.ServeOperation(listRec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("ListRoleTags"), url.Values{"RoleName": {roleName}})
	if listRec.Code != http.StatusOK ||
		!strings.Contains(listRec.Body.String(), "<Key>Environment</Key>") ||
		!strings.Contains(listRec.Body.String(), "<Value>dev</Value>") {
		t.Fatalf("ListRoleTags status=%d body=%s", listRec.Code, listRec.Body.String())
	}

	untag := url.Values{
		"RoleName":         {roleName},
		"TagKeys.member.1": {"terraform-aws-modules"},
	}
	untagRec := httptest.NewRecorder()
	h.ServeOperation(untagRec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("UntagRole"), untag)
	if untagRec.Code != http.StatusOK {
		t.Fatalf("UntagRole status=%d body=%s", untagRec.Code, untagRec.Body.String())
	}

	after := httptest.NewRecorder()
	h.ServeOperation(after, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("ListRoleTags"), url.Values{"RoleName": {roleName}})
	if after.Code != http.StatusOK ||
		strings.Contains(after.Body.String(), "terraform-aws-modules") ||
		!strings.Contains(after.Body.String(), "<Key>Environment</Key>") {
		t.Fatalf("ListRoleTags after untag status=%d body=%s", after.Code, after.Body.String())
	}

	missing := httptest.NewRecorder()
	h.ServeOperation(missing, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("TagRole"), url.Values{
		"RoleName":            {"no-such-role"},
		"Tags.member.1.Key":   {"k"},
		"Tags.member.1.Value": {"v"},
	})
	if missing.Code == http.StatusOK || !strings.Contains(missing.Body.String(), "NoSuchEntity") {
		t.Fatalf("TagRole missing role status=%d body=%s", missing.Code, missing.Body.String())
	}

	del := httptest.NewRecorder()
	h.ServeOperation(del, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("DeleteRole"), url.Values{"RoleName": {roleName}})
	if del.Code != http.StatusOK {
		t.Fatalf("DeleteRole status=%d body=%s", del.Code, del.Body.String())
	}
}

func TestTagPolicyLifecycle(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	policyDoc := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":["secretsmanager:GetSecretValue"],"Resource":["*"]}]}`
	policyName := "demoapp-dev-rds-proxy-policy"
	createPolicy := url.Values{
		"PolicyName":     {policyName},
		"PolicyDocument": {policyDoc},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("CreatePolicy"), createPolicy)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreatePolicy status=%d body=%s", rec.Code, rec.Body.String())
	}

	policyARN := "arn:aws:iam::123456789012:policy/" + policyName
	tag := url.Values{
		"PolicyArn":           {policyARN},
		"Tags.member.1.Key":   {"Environment"},
		"Tags.member.1.Value": {"dev"},
		"Tags.member.2.Key":   {"terraform-aws-modules"},
		"Tags.member.2.Value": {"rds-proxy"},
	}
	tagRec := httptest.NewRecorder()
	h.ServeOperation(tagRec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("TagPolicy"), tag)
	if tagRec.Code != http.StatusOK || !strings.Contains(tagRec.Body.String(), "<TagPolicyResult/>") {
		t.Fatalf("TagPolicy status=%d body=%s", tagRec.Code, tagRec.Body.String())
	}

	listRec := httptest.NewRecorder()
	h.ServeOperation(listRec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("ListPolicyTags"), url.Values{"PolicyArn": {policyARN}})
	if listRec.Code != http.StatusOK ||
		!strings.Contains(listRec.Body.String(), "<Key>Environment</Key>") ||
		!strings.Contains(listRec.Body.String(), "<Value>dev</Value>") {
		t.Fatalf("ListPolicyTags status=%d body=%s", listRec.Code, listRec.Body.String())
	}

	untag := url.Values{
		"PolicyArn":        {policyARN},
		"TagKeys.member.1": {"terraform-aws-modules"},
	}
	untagRec := httptest.NewRecorder()
	h.ServeOperation(untagRec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("UntagPolicy"), untag)
	if untagRec.Code != http.StatusOK {
		t.Fatalf("UntagPolicy status=%d body=%s", untagRec.Code, untagRec.Body.String())
	}

	after := httptest.NewRecorder()
	h.ServeOperation(after, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("ListPolicyTags"), url.Values{"PolicyArn": {policyARN}})
	if after.Code != http.StatusOK ||
		strings.Contains(after.Body.String(), "terraform-aws-modules") ||
		!strings.Contains(after.Body.String(), "<Key>Environment</Key>") {
		t.Fatalf("ListPolicyTags after untag status=%d body=%s", after.Code, after.Body.String())
	}

	missing := httptest.NewRecorder()
	h.ServeOperation(missing, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("TagPolicy"), url.Values{
		"PolicyArn":           {"arn:aws:iam::123456789012:policy/no-such-policy"},
		"Tags.member.1.Key":   {"k"},
		"Tags.member.1.Value": {"v"},
	})
	if missing.Code == http.StatusOK || !strings.Contains(missing.Body.String(), "NoSuchEntity") {
		t.Fatalf("TagPolicy missing policy status=%d body=%s", missing.Code, missing.Body.String())
	}

	delPol := httptest.NewRecorder()
	h.ServeOperation(delPol, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("DeletePolicy"), url.Values{"PolicyArn": {policyARN}})
	if delPol.Code != http.StatusOK {
		t.Fatalf("DeletePolicy status=%d body=%s", delPol.Code, delPol.Body.String())
	}
}

func TestGetRoleAssumeRolePolicyDocumentURLEncoded(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	assumeDoc := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"rds.amazonaws.com"},"Action":"sts:AssumeRole"}]}`
	encoded := strings.ReplaceAll(url.QueryEscape(assumeDoc), "+", "%20")
	createRole := url.Values{
		"RoleName":                 {"simulith-verify-role"},
		"AssumeRolePolicyDocument": {assumeDoc},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("CreateRole"), createRole)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateRole status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "<AssumeRolePolicyDocument>"+encoded+"</AssumeRolePolicyDocument>") {
		t.Fatalf("CreateRole should URL-encode AssumeRolePolicyDocument; body=%s", rec.Body.String())
	}

	get := httptest.NewRecorder()
	h.ServeOperation(get, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("GetRole"), url.Values{"RoleName": {"simulith-verify-role"}})
	if get.Code != http.StatusOK {
		t.Fatalf("GetRole status=%d body=%s", get.Code, get.Body.String())
	}
	if !strings.Contains(get.Body.String(), "<AssumeRolePolicyDocument>"+encoded+"</AssumeRolePolicyDocument>") {
		t.Fatalf("GetRole should URL-encode AssumeRolePolicyDocument; body=%s", get.Body.String())
	}
}

func TestUpdateRoleAssumeRolePolicyDocumentURLEncoded(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	initialDoc := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"rds.amazonaws.com"},"Action":"sts:AssumeRole"}]}`
	assumeDoc := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"lambda.amazonaws.com"},"Action":"sts:AssumeRole"}]}`
	encoded := strings.ReplaceAll(url.QueryEscape(assumeDoc), "+", "%20")
	createRole := url.Values{
		"RoleName":                 {"simulith-update-role"},
		"AssumeRolePolicyDocument": {initialDoc},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("CreateRole"), createRole)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateRole status=%d body=%s", rec.Code, rec.Body.String())
	}

	update := url.Values{
		"RoleName":                 {"simulith-update-role"},
		"AssumeRolePolicyDocument": {assumeDoc},
	}
	up := httptest.NewRecorder()
	h.ServeOperation(up, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("UpdateRole"), update)
	if up.Code != http.StatusOK {
		t.Fatalf("UpdateRole status=%d body=%s", up.Code, up.Body.String())
	}
	if !strings.Contains(up.Body.String(), "<AssumeRolePolicyDocument>"+encoded+"</AssumeRolePolicyDocument>") {
		t.Fatalf("UpdateRole should URL-encode AssumeRolePolicyDocument; body=%s", up.Body.String())
	}
}

func TestGetPolicyReturnsDescription(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	policyDoc := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":"s3:*","Resource":"*"}]}`
	createPolicy := url.Values{
		"PolicyName":     {"simulith-verify-policy"},
		"PolicyDocument": {policyDoc},
		"Description":    {"simulith verify get policy"},
	}
	rec := httptest.NewRecorder()
	h.ServeOperation(rec, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("CreatePolicy"), createPolicy)
	if rec.Code != http.StatusOK {
		t.Fatalf("CreatePolicy status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "<Description>") {
		t.Fatalf("CreatePolicy should omit Description: %s", rec.Body.String())
	}

	policyARN := "arn:aws:iam::123456789012:policy/simulith-verify-policy"
	get := httptest.NewRecorder()
	h.ServeOperation(get, httptest.NewRequest(http.MethodPost, "/", nil), iamOp("GetPolicy"), url.Values{"PolicyArn": {policyARN}})
	if get.Code != http.StatusOK {
		t.Fatalf("GetPolicy status=%d body=%s", get.Code, get.Body.String())
	}
	if !strings.Contains(get.Body.String(), "<Description>simulith verify get policy</Description>") {
		t.Fatalf("GetPolicy missing Description: %s", get.Body.String())
	}
}
