package cognito

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func TestCreateUserPool_client_group_jwks(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	op := contracts.Operation{Name: "CreateUserPool", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(`{"PoolName":"demoapp-local","UsernameAttributes":["email"]}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateUserPool status=%d body=%s", rec.Code, rec.Body.String())
	}
	var created struct {
		UserPool struct {
			Id   string `json:"Id"`
			Name string `json:"Name"`
			Arn  string `json:"Arn"`
		} `json:"UserPool"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.UserPool.Name != "demoapp-local" || created.UserPool.Id == "" || created.UserPool.Arn == "" {
		t.Fatalf("unexpected pool: %+v", created.UserPool)
	}
	if !strings.HasPrefix(created.UserPool.Id, "us-east-1_") {
		t.Fatalf("pool id shape: %s", created.UserPool.Id)
	}

	clientRec := httptest.NewRecorder()
	clientOp := contracts.Operation{Name: "CreateUserPoolClient", Protocol: contracts.JSONProtocol11}
	body := []byte(`{"UserPoolId":"` + created.UserPool.Id + `","ClientName":"app","ExplicitAuthFlows":["ALLOW_USER_PASSWORD_AUTH"]}`)
	h.ServeOperation(clientRec, clientOp, body)
	if clientRec.Code != http.StatusOK {
		t.Fatalf("CreateUserPoolClient status=%d body=%s", clientRec.Code, clientRec.Body.String())
	}
	var clientOut struct {
		UserPoolClient struct {
			ClientId   string `json:"ClientId"`
			ClientName string `json:"ClientName"`
		} `json:"UserPoolClient"`
	}
	if err := json.Unmarshal(clientRec.Body.Bytes(), &clientOut); err != nil {
		t.Fatalf("decode client: %v", err)
	}
	if clientOut.UserPoolClient.ClientId == "" || clientOut.UserPoolClient.ClientName != "app" {
		t.Fatalf("unexpected client: %+v", clientOut.UserPoolClient)
	}

	groupRec := httptest.NewRecorder()
	groupOp := contracts.Operation{Name: "CreateGroup", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(groupRec, groupOp, []byte(`{"UserPoolId":"`+created.UserPool.Id+`","GroupName":"admin"}`))
	if groupRec.Code != http.StatusOK {
		t.Fatalf("CreateGroup status=%d body=%s", groupRec.Code, groupRec.Body.String())
	}

	jwksReq := httptest.NewRequest(http.MethodGet, "/"+created.UserPool.Id+"/.well-known/jwks.json", nil)
	jwksRec := httptest.NewRecorder()
	h.ServeHTTP(jwksRec, jwksReq)
	if jwksRec.Code != http.StatusOK {
		t.Fatalf("JWKS status=%d body=%s", jwksRec.Code, jwksRec.Body.String())
	}
	var jwks struct {
		Keys []map[string]any `json:"keys"`
	}
	if err := json.Unmarshal(jwksRec.Body.Bytes(), &jwks); err != nil {
		t.Fatalf("decode jwks: %v", err)
	}
	if len(jwks.Keys) != 1 || jwks.Keys[0]["kty"] != "RSA" {
		t.Fatalf("unexpected jwks: %s", jwksRec.Body.String())
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeUserPool", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(descRec, descOp, []byte(`{"UserPoolId":"`+created.UserPool.Id+`"}`))
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeUserPool status=%d body=%s", descRec.Code, descRec.Body.String())
	}
}

func TestSetGetUserPoolMfaConfig(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	createOp := contracts.Operation{Name: "CreateUserPool", Protocol: contracts.JSONProtocol11}
	createRec := httptest.NewRecorder()
	h.ServeOperation(createRec, createOp, []byte(`{"PoolName":"demoapp-mfa"}`))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateUserPool status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		UserPool struct {
			Id string `json:"Id"`
		} `json:"UserPool"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	poolID := created.UserPool.Id

	getOp := contracts.Operation{Name: "GetUserPoolMfaConfig", Protocol: contracts.JSONProtocol11}
	beforeRec := httptest.NewRecorder()
	h.ServeOperation(beforeRec, getOp, []byte(`{"UserPoolId":"`+poolID+`"}`))
	if beforeRec.Code != http.StatusOK {
		t.Fatalf("GetUserPoolMfaConfig (default) status=%d body=%s", beforeRec.Code, beforeRec.Body.String())
	}
	var before map[string]any
	if err := json.Unmarshal(beforeRec.Body.Bytes(), &before); err != nil {
		t.Fatalf("decode default MFA: %v", err)
	}
	if before["MfaConfiguration"] != "OFF" {
		t.Fatalf("default MFA: %+v", before)
	}

	setOp := contracts.Operation{Name: "SetUserPoolMfaConfig", Protocol: contracts.JSONProtocol11}
	setRec := httptest.NewRecorder()
	h.ServeOperation(setRec, setOp, []byte(`{"UserPoolId":"`+poolID+`","MfaConfiguration":"OPTIONAL","SoftwareTokenMfaConfiguration":{"Enabled":true}}`))
	if setRec.Code != http.StatusOK {
		t.Fatalf("SetUserPoolMfaConfig status=%d body=%s", setRec.Code, setRec.Body.String())
	}
	var setOut map[string]any
	if err := json.Unmarshal(setRec.Body.Bytes(), &setOut); err != nil {
		t.Fatalf("decode set MFA: %v", err)
	}
	if setOut["MfaConfiguration"] != "OPTIONAL" {
		t.Fatalf("set MFA: %+v", setOut)
	}
	sw, ok := setOut["SoftwareTokenMfaConfiguration"].(map[string]any)
	if !ok || sw["Enabled"] != true {
		t.Fatalf("software token MFA: %+v", setOut)
	}

	afterRec := httptest.NewRecorder()
	h.ServeOperation(afterRec, getOp, []byte(`{"UserPoolId":"`+poolID+`"}`))
	if afterRec.Code != http.StatusOK {
		t.Fatalf("GetUserPoolMfaConfig status=%d body=%s", afterRec.Code, afterRec.Body.String())
	}
	var after map[string]any
	if err := json.Unmarshal(afterRec.Body.Bytes(), &after); err != nil {
		t.Fatalf("decode get MFA: %v", err)
	}
	if after["MfaConfiguration"] != "OPTIONAL" {
		t.Fatalf("get MFA: %+v", after)
	}

	missingRec := httptest.NewRecorder()
	h.ServeOperation(missingRec, getOp, []byte(`{"UserPoolId":"us-east-1_missing"}`))
	if missingRec.Code != http.StatusBadRequest {
		t.Fatalf("missing pool status=%d body=%s", missingRec.Code, missingRec.Body.String())
	}
	if !strings.Contains(missingRec.Body.String(), "ResourceNotFoundException") {
		t.Fatalf("missing pool error: %s", missingRec.Body.String())
	}
}

func TestCreateUserPoolClient_allowedOAuthFlowsUserPoolClientDefaultFalse(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	createOp := contracts.Operation{Name: "CreateUserPool", Protocol: contracts.JSONProtocol11}
	createRec := httptest.NewRecorder()
	h.ServeOperation(createRec, createOp, []byte(`{"PoolName":"demoapp-oauth-default"}`))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateUserPool status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		UserPool struct {
			Id string `json:"Id"`
		} `json:"UserPool"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode pool: %v", err)
	}

	clientOp := contracts.Operation{Name: "CreateUserPoolClient", Protocol: contracts.JSONProtocol11}
	clientRec := httptest.NewRecorder()
	h.ServeOperation(clientRec, clientOp, []byte(`{"UserPoolId":"`+created.UserPool.Id+`","ClientName":"app","ExplicitAuthFlows":["ALLOW_USER_PASSWORD_AUTH"]}`))
	if clientRec.Code != http.StatusOK {
		t.Fatalf("CreateUserPoolClient status=%d body=%s", clientRec.Code, clientRec.Body.String())
	}
	var clientOut struct {
		UserPoolClient map[string]any `json:"UserPoolClient"`
	}
	if err := json.Unmarshal(clientRec.Body.Bytes(), &clientOut); err != nil {
		t.Fatalf("decode client: %v", err)
	}
	if clientOut.UserPoolClient["AllowedOAuthFlowsUserPoolClient"] != false {
		t.Fatalf("AllowedOAuthFlowsUserPoolClient: %+v", clientOut.UserPoolClient["AllowedOAuthFlowsUserPoolClient"])
	}

	descOp := contracts.Operation{Name: "DescribeUserPoolClient", Protocol: contracts.JSONProtocol11}
	descRec := httptest.NewRecorder()
	h.ServeOperation(descRec, descOp, []byte(`{"UserPoolId":"`+created.UserPool.Id+`","ClientId":"`+clientOut.UserPoolClient["ClientId"].(string)+`"}`))
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeUserPoolClient status=%d body=%s", descRec.Code, descRec.Body.String())
	}
	var described struct {
		UserPoolClient map[string]any `json:"UserPoolClient"`
	}
	if err := json.Unmarshal(descRec.Body.Bytes(), &described); err != nil {
		t.Fatalf("decode describe: %v", err)
	}
	if described.UserPoolClient["AllowedOAuthFlowsUserPoolClient"] != false {
		t.Fatalf("describe AllowedOAuthFlowsUserPoolClient: %+v", described.UserPoolClient["AllowedOAuthFlowsUserPoolClient"])
	}
}

func TestUpdateUserPoolClient(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	createOp := contracts.Operation{Name: "CreateUserPool", Protocol: contracts.JSONProtocol11}
	createRec := httptest.NewRecorder()
	h.ServeOperation(createRec, createOp, []byte(`{"PoolName":"demoapp-client-update"}`))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateUserPool status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		UserPool struct {
			Id string `json:"Id"`
		} `json:"UserPool"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode pool: %v", err)
	}

	clientOp := contracts.Operation{Name: "CreateUserPoolClient", Protocol: contracts.JSONProtocol11}
	clientRec := httptest.NewRecorder()
	h.ServeOperation(clientRec, clientOp, []byte(`{"UserPoolId":"`+created.UserPool.Id+`","ClientName":"app","ExplicitAuthFlows":["ALLOW_USER_PASSWORD_AUTH"]}`))
	if clientRec.Code != http.StatusOK {
		t.Fatalf("CreateUserPoolClient status=%d body=%s", clientRec.Code, clientRec.Body.String())
	}
	var clientOut struct {
		UserPoolClient struct {
			ClientId string `json:"ClientId"`
		} `json:"UserPoolClient"`
	}
	if err := json.Unmarshal(clientRec.Body.Bytes(), &clientOut); err != nil {
		t.Fatalf("decode client: %v", err)
	}

	updateOp := contracts.Operation{Name: "UpdateUserPoolClient", Protocol: contracts.JSONProtocol11}
	updateRec := httptest.NewRecorder()
	updateBody := `{"UserPoolId":"` + created.UserPool.Id + `","ClientId":"` + clientOut.UserPoolClient.ClientId + `","PreventUserExistenceErrors":"ENABLED","EnableTokenRevocation":true,"AccessTokenValidity":1,"IdTokenValidity":1,"RefreshTokenValidity":30,"TokenValidityUnits":{"AccessToken":"hours","IdToken":"hours","RefreshToken":"days"},"CallbackURLs":["http://localhost:5173/callback"],"LogoutURLs":["http://localhost:5173"],"SupportedIdentityProviders":["COGNITO"]}`
	h.ServeOperation(updateRec, updateOp, []byte(updateBody))
	if updateRec.Code != http.StatusOK {
		t.Fatalf("UpdateUserPoolClient status=%d body=%s", updateRec.Code, updateRec.Body.String())
	}
	var updated struct {
		UserPoolClient map[string]any `json:"UserPoolClient"`
	}
	if err := json.Unmarshal(updateRec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode update: %v", err)
	}
	if updated.UserPoolClient["PreventUserExistenceErrors"] != "ENABLED" {
		t.Fatalf("PreventUserExistenceErrors: %+v", updated.UserPoolClient)
	}
	if updated.UserPoolClient["EnableTokenRevocation"] != true {
		t.Fatalf("EnableTokenRevocation: %+v", updated.UserPoolClient)
	}

	descOp := contracts.Operation{Name: "DescribeUserPoolClient", Protocol: contracts.JSONProtocol11}
	descRec := httptest.NewRecorder()
	h.ServeOperation(descRec, descOp, []byte(`{"UserPoolId":"`+created.UserPool.Id+`","ClientId":"`+clientOut.UserPoolClient.ClientId+`"}`))
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeUserPoolClient status=%d body=%s", descRec.Code, descRec.Body.String())
	}
	var described struct {
		UserPoolClient map[string]any `json:"UserPoolClient"`
	}
	if err := json.Unmarshal(descRec.Body.Bytes(), &described); err != nil {
		t.Fatalf("decode describe: %v", err)
	}
	if described.UserPoolClient["PreventUserExistenceErrors"] != "ENABLED" {
		t.Fatalf("describe PreventUserExistenceErrors: %+v", described.UserPoolClient)
	}
}

func TestUserPoolTagResource(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	createOp := contracts.Operation{Name: "CreateUserPool", Protocol: contracts.JSONProtocol11}
	createRec := httptest.NewRecorder()
	h.ServeOperation(createRec, createOp, []byte(`{"PoolName":"demoapp-tags"}`))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateUserPool status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		UserPool struct {
			Id  string `json:"Id"`
			Arn string `json:"Arn"`
		} `json:"UserPool"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.UserPool.Arn == "" {
		t.Fatal("expected pool ARN")
	}

	tagOp := contracts.Operation{Name: "TagResource", Protocol: contracts.JSONProtocol11}
	tagRec := httptest.NewRecorder()
	tagBody := `{"ResourceArn":"` + created.UserPool.Arn + `","Tags":{"Environment":"dev","ManagedBy":"terraform"}}`
	h.ServeOperation(tagRec, tagOp, []byte(tagBody))
	if tagRec.Code != http.StatusOK {
		t.Fatalf("TagResource status=%d body=%s", tagRec.Code, tagRec.Body.String())
	}

	listOp := contracts.Operation{Name: "ListTagsForResource", Protocol: contracts.JSONProtocol11}
	listRec := httptest.NewRecorder()
	h.ServeOperation(listRec, listOp, []byte(`{"ResourceArn":"`+created.UserPool.Arn+`"}`))
	if listRec.Code != http.StatusOK {
		t.Fatalf("ListTagsForResource status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	var listed struct {
		Tags map[string]string `json:"Tags"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode tags: %v", err)
	}
	if listed.Tags["Environment"] != "dev" || listed.Tags["ManagedBy"] != "terraform" {
		t.Fatalf("unexpected tags: %+v", listed.Tags)
	}

	untagOp := contracts.Operation{Name: "UntagResource", Protocol: contracts.JSONProtocol11}
	untagRec := httptest.NewRecorder()
	h.ServeOperation(untagRec, untagOp, []byte(`{"ResourceArn":"`+created.UserPool.Arn+`","TagKeys":["ManagedBy"]}`))
	if untagRec.Code != http.StatusOK {
		t.Fatalf("UntagResource status=%d body=%s", untagRec.Code, untagRec.Body.String())
	}

	listAfterRec := httptest.NewRecorder()
	h.ServeOperation(listAfterRec, listOp, []byte(`{"ResourceArn":"`+created.UserPool.Arn+`"}`))
	if listAfterRec.Code != http.StatusOK {
		t.Fatalf("ListTagsForResource after untag status=%d body=%s", listAfterRec.Code, listAfterRec.Body.String())
	}
	var after struct {
		Tags map[string]string `json:"Tags"`
	}
	if err := json.Unmarshal(listAfterRec.Body.Bytes(), &after); err != nil {
		t.Fatalf("decode after untag: %v", err)
	}
	if after.Tags["Environment"] != "dev" {
		t.Fatalf("expected Environment tag retained: %+v", after.Tags)
	}
	if _, ok := after.Tags["ManagedBy"]; ok {
		t.Fatalf("ManagedBy should be removed: %+v", after.Tags)
	}
}

func TestUserPoolSchemaAttributes(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	json11 := contracts.JSONProtocol11

	createOp := contracts.Operation{Name: "CreateUserPool", Protocol: json11}
	createRec := httptest.NewRecorder()
	createBody := `{
		"PoolName":"demoapp-schema",
		"Schema":[
			{"Name":"email","AttributeDataType":"String","Required":true,"Mutable":true},
			{"Name":"tenantId","AttributeDataType":"String","Required":false,"Mutable":true}
		],
		"DeletionProtection":"INACTIVE"
	}`
	h.ServeOperation(createRec, createOp, []byte(createBody))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateUserPool status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		UserPool struct {
			Id                string `json:"Id"`
			DeletionProtection string `json:"DeletionProtection"`
			SchemaAttributes []struct {
				Name string `json:"Name"`
			} `json:"SchemaAttributes"`
		} `json:"UserPool"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.UserPool.DeletionProtection != "INACTIVE" {
		t.Fatalf("DeletionProtection: %q", created.UserPool.DeletionProtection)
	}
	if len(created.UserPool.SchemaAttributes) != 2 {
		t.Fatalf("SchemaAttributes len=%d", len(created.UserPool.SchemaAttributes))
	}
	if created.UserPool.SchemaAttributes[0].Name != "email" ||
		created.UserPool.SchemaAttributes[1].Name != "custom:tenantId" {
		t.Fatalf("unexpected schema attrs: %+v", created.UserPool.SchemaAttributes)
	}

	addOp := contracts.Operation{Name: "AddCustomAttributes", Protocol: json11}
	addRec := httptest.NewRecorder()
	h.ServeOperation(addRec, addOp, []byte(`{
		"UserPoolId":"`+created.UserPool.Id+`",
		"CustomAttributes":[
			{"Name":"docNumber","AttributeDataType":"String","Mutable":true}
		]
	}`))
	if addRec.Code != http.StatusOK {
		t.Fatalf("AddCustomAttributes status=%d body=%s", addRec.Code, addRec.Body.String())
	}

	descOp := contracts.Operation{Name: "DescribeUserPool", Protocol: json11}
	descRec := httptest.NewRecorder()
	h.ServeOperation(descRec, descOp, []byte(`{"UserPoolId":"`+created.UserPool.Id+`"}`))
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeUserPool status=%d body=%s", descRec.Code, descRec.Body.String())
	}
	var described struct {
		UserPool struct {
			SchemaAttributes []struct {
				Name string `json:"Name"`
			} `json:"SchemaAttributes"`
			Schema []any `json:"Schema"`
		} `json:"UserPool"`
	}
	if err := json.Unmarshal(descRec.Body.Bytes(), &described); err != nil {
		t.Fatalf("decode describe: %v", err)
	}
	if len(described.UserPool.Schema) != 0 {
		t.Fatalf("Schema should not be in describe output: %+v", described.UserPool.Schema)
	}
	if len(described.UserPool.SchemaAttributes) != 3 {
		t.Fatalf("SchemaAttributes len=%d", len(described.UserPool.SchemaAttributes))
	}
	names := []string{
		described.UserPool.SchemaAttributes[0].Name,
		described.UserPool.SchemaAttributes[1].Name,
		described.UserPool.SchemaAttributes[2].Name,
	}
	if names[0] != "email" || names[1] != "custom:tenantId" || names[2] != "custom:docNumber" {
		t.Fatalf("unexpected names: %v", names)
	}
}

func TestUserPoolAdvancedConfigRoundTrip(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	json11 := contracts.JSONProtocol11

	createOp := contracts.Operation{Name: "CreateUserPool", Protocol: json11}
	createRec := httptest.NewRecorder()
	createBody := `{
		"PoolName":"demoapp-advanced",
		"AccountRecoverySetting":{"RecoveryMechanisms":[{"Name":"verified_email","Priority":1}]},
		"AdminCreateUserConfig":{"AllowAdminCreateUserOnly":false},
		"UserAttributeUpdateSettings":{"AttributesRequireVerificationBeforeUpdate":["email"]},
		"LambdaConfig":{"PreSignUp":"arn:aws:lambda:us-east-1:123456789012:function:demo-pre-signup","PostConfirmation":"arn:aws:lambda:us-east-1:123456789012:function:demo-post-confirmation"}
	}`
	h.ServeOperation(createRec, createOp, []byte(createBody))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateUserPool status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		UserPool struct {
			Id string `json:"Id"`
		} `json:"UserPool"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	descOp := contracts.Operation{Name: "DescribeUserPool", Protocol: json11}
	descRec := httptest.NewRecorder()
	h.ServeOperation(descRec, descOp, []byte(`{"UserPoolId":"`+created.UserPool.Id+`"}`))
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeUserPool status=%d body=%s", descRec.Code, descRec.Body.String())
	}
	var described struct {
		UserPool struct {
			AccountRecoverySetting struct {
				RecoveryMechanisms []struct {
					Name     string `json:"Name"`
					Priority int    `json:"Priority"`
				} `json:"RecoveryMechanisms"`
			} `json:"AccountRecoverySetting"`
			AdminCreateUserConfig struct {
				AllowAdminCreateUserOnly bool `json:"AllowAdminCreateUserOnly"`
			} `json:"AdminCreateUserConfig"`
			UserAttributeUpdateSettings struct {
				AttributesRequireVerificationBeforeUpdate []string `json:"AttributesRequireVerificationBeforeUpdate"`
			} `json:"UserAttributeUpdateSettings"`
			LambdaConfig struct {
				PreSignUp        string `json:"PreSignUp"`
				PostConfirmation string `json:"PostConfirmation"`
			} `json:"LambdaConfig"`
		} `json:"UserPool"`
	}
	if err := json.Unmarshal(descRec.Body.Bytes(), &described); err != nil {
		t.Fatalf("decode describe: %v", err)
	}
	if len(described.UserPool.AccountRecoverySetting.RecoveryMechanisms) != 1 ||
		described.UserPool.AccountRecoverySetting.RecoveryMechanisms[0].Name != "verified_email" {
		t.Fatalf("AccountRecoverySetting: %+v", described.UserPool.AccountRecoverySetting)
	}
	if described.UserPool.AdminCreateUserConfig.AllowAdminCreateUserOnly {
		t.Fatalf("AllowAdminCreateUserOnly should be false")
	}
	if len(described.UserPool.UserAttributeUpdateSettings.AttributesRequireVerificationBeforeUpdate) != 1 ||
		described.UserPool.UserAttributeUpdateSettings.AttributesRequireVerificationBeforeUpdate[0] != "email" {
		t.Fatalf("UserAttributeUpdateSettings: %+v", described.UserPool.UserAttributeUpdateSettings)
	}
	if !strings.Contains(described.UserPool.LambdaConfig.PostConfirmation, "demo-post-confirmation") {
		t.Fatalf("PostConfirmation: %+v", described.UserPool.LambdaConfig)
	}
	if !strings.Contains(described.UserPool.LambdaConfig.PreSignUp, "demo-pre-signup") {
		t.Fatalf("PreSignUp: %+v", described.UserPool.LambdaConfig)
	}
}

func TestHandles_jwksPath(t *testing.T) {
	t.Parallel()
	h := &Handler{}
	req := httptest.NewRequest(http.MethodGet, "/us-east-1_AbCdEfGhI/.well-known/jwks.json", nil)
	if !h.Handles(req) {
		t.Fatal("expected Handles true")
	}
	post := httptest.NewRequest(http.MethodPost, "/us-east-1_AbCdEfGhI/.well-known/jwks.json", nil)
	if h.Handles(post) {
		t.Fatal("expected Handles false for POST")
	}
}
