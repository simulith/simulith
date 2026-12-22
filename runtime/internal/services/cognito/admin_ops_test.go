package cognito

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/contracts"
)

func TestAdminCreateUser_setPassword_initiateAuth_jwt(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	poolRec := httptest.NewRecorder()
	h.ServeOperation(poolRec, contracts.Operation{Name: "CreateUserPool", Protocol: contracts.JSONProtocol11},
		[]byte(`{"PoolName":"admin-pool"}`))
	if poolRec.Code != http.StatusOK {
		t.Fatalf("CreateUserPool status=%d body=%s", poolRec.Code, poolRec.Body.String())
	}
	var poolOut struct {
		UserPool struct {
			Id string `json:"Id"`
		} `json:"UserPool"`
	}
	_ = json.Unmarshal(poolRec.Body.Bytes(), &poolOut)

	clientRec := httptest.NewRecorder()
	h.ServeOperation(clientRec, contracts.Operation{Name: "CreateUserPoolClient", Protocol: contracts.JSONProtocol11},
		[]byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","ClientName":"app"}`))
	var clientOut struct {
		UserPoolClient struct {
			ClientId string `json:"ClientId"`
		} `json:"UserPoolClient"`
	}
	_ = json.Unmarshal(clientRec.Body.Bytes(), &clientOut)

	createRec := httptest.NewRecorder()
	h.ServeOperation(createRec, contracts.Operation{Name: "AdminCreateUser", Protocol: contracts.JSONProtocol11},
		[]byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","Username":"alice","UserAttributes":[{"Name":"email","Value":"alice@example.com"}]}`))
	if createRec.Code != http.StatusOK {
		t.Fatalf("AdminCreateUser status=%d body=%s", createRec.Code, createRec.Body.String())
	}

	pwdRec := httptest.NewRecorder()
	h.ServeOperation(pwdRec, contracts.Operation{Name: "AdminSetUserPassword", Protocol: contracts.JSONProtocol11},
		[]byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","Username":"alice","Password":"Secret123!","Permanent":true}`))
	if pwdRec.Code != http.StatusOK {
		t.Fatalf("AdminSetUserPassword status=%d body=%s", pwdRec.Code, pwdRec.Body.String())
	}

	authBody, _ := json.Marshal(map[string]any{
		"UserPoolId": poolOut.UserPool.Id,
		"ClientId":   clientOut.UserPoolClient.ClientId,
		"AuthFlow":   "ADMIN_USER_PASSWORD_AUTH",
		"AuthParameters": map[string]string{
			"USERNAME": "alice",
			"PASSWORD": "Secret123!",
		},
	})
	authRec := httptest.NewRecorder()
	h.ServeOperation(authRec, contracts.Operation{Name: "AdminInitiateAuth", Protocol: contracts.JSONProtocol11}, authBody)
	if authRec.Code != http.StatusOK {
		t.Fatalf("AdminInitiateAuth status=%d body=%s", authRec.Code, authRec.Body.String())
	}
	var authOut struct {
		AuthenticationResult struct {
			AccessToken string `json:"AccessToken"`
			IdToken     string `json:"IdToken"`
			TokenType   string `json:"TokenType"`
		} `json:"AuthenticationResult"`
	}
	if err := json.Unmarshal(authRec.Body.Bytes(), &authOut); err != nil {
		t.Fatal(err)
	}
	if authOut.AuthenticationResult.AccessToken == "" || authOut.AuthenticationResult.IdToken == "" {
		t.Fatalf("missing tokens: %+v", authOut)
	}
	if authOut.AuthenticationResult.TokenType != "Bearer" {
		t.Fatalf("token type: %s", authOut.AuthenticationResult.TokenType)
	}

	pool, err := h.Store.GetUserPool(t.Context(), poolOut.UserPool.Id)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := verifyRS256JWT(authOut.AuthenticationResult.AccessToken, pool.JWKSJSON, pool.PrivateKeyPEM)
	if err != nil {
		t.Fatalf("verify access token: %v", err)
	}
	if claims["token_use"] != "access" || claims["username"] != "alice" {
		t.Fatalf("access claims: %+v", claims)
	}
	idClaims, err := verifyRS256JWT(authOut.AuthenticationResult.IdToken, pool.JWKSJSON, pool.PrivateKeyPEM)
	if err != nil {
		t.Fatalf("verify id token: %v", err)
	}
	if idClaims["token_use"] != "id" || idClaims["email"] != "alice@example.com" {
		t.Fatalf("id claims: %+v", idClaims)
	}

	disRec := httptest.NewRecorder()
	h.ServeOperation(disRec, contracts.Operation{Name: "AdminDisableUser", Protocol: contracts.JSONProtocol11},
		[]byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","Username":"alice"}`))
	if disRec.Code != http.StatusOK {
		t.Fatalf("AdminDisableUser status=%d", disRec.Code)
	}
	auth2 := httptest.NewRecorder()
	h.ServeOperation(auth2, contracts.Operation{Name: "AdminInitiateAuth", Protocol: contracts.JSONProtocol11}, authBody)
	if auth2.Code == http.StatusOK || !strings.Contains(auth2.Body.String(), "NotAuthorizedException") {
		t.Fatalf("expected NotAuthorized for disabled user, got %d %s", auth2.Code, auth2.Body.String())
	}
}

func TestListUsers_pagination(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	json11 := contracts.JSONProtocol11

	poolRec := httptest.NewRecorder()
	h.ServeOperation(poolRec, contracts.Operation{Name: "CreateUserPool", Protocol: json11},
		[]byte(`{"PoolName":"list-users-pool"}`))
	if poolRec.Code != http.StatusOK {
		t.Fatalf("CreateUserPool status=%d body=%s", poolRec.Code, poolRec.Body.String())
	}
	var poolOut struct {
		UserPool struct {
			Id string `json:"Id"`
		} `json:"UserPool"`
	}
	if err := json.Unmarshal(poolRec.Body.Bytes(), &poolOut); err != nil {
		t.Fatalf("decode pool: %v", err)
	}

	createUser := func(username, doc string) {
		rec := httptest.NewRecorder()
		body := `{"UserPoolId":"` + poolOut.UserPool.Id + `","Username":"` + username + `","MessageAction":"SUPPRESS","UserAttributes":[{"Name":"custom:docNumber","Value":"` + doc + `"}]}`
		h.ServeOperation(rec, contracts.Operation{Name: "AdminCreateUser", Protocol: json11}, []byte(body))
		if rec.Code != http.StatusOK {
			t.Fatalf("AdminCreateUser %s status=%d body=%s", username, rec.Code, rec.Body.String())
		}
	}
	createUser("alice", "111")
	createUser("bob", "222")
	createUser("carol", "333")

	listOp := contracts.Operation{Name: "ListUsers", Protocol: json11}
	page1 := httptest.NewRecorder()
	h.ServeOperation(page1, listOp, []byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","Limit":2}`))
	if page1.Code != http.StatusOK {
		t.Fatalf("ListUsers page1 status=%d body=%s", page1.Code, page1.Body.String())
	}
	var first struct {
		Users           []map[string]any `json:"Users"`
		PaginationToken string           `json:"PaginationToken"`
	}
	if err := json.Unmarshal(page1.Body.Bytes(), &first); err != nil {
		t.Fatalf("decode page1: %v", err)
	}
	if len(first.Users) != 2 || first.PaginationToken == "" {
		t.Fatalf("page1: users=%d token=%q", len(first.Users), first.PaginationToken)
	}

	page2 := httptest.NewRecorder()
	h.ServeOperation(page2, listOp, []byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","Limit":2,"PaginationToken":"`+first.PaginationToken+`"}`))
	if page2.Code != http.StatusOK {
		t.Fatalf("ListUsers page2 status=%d body=%s", page2.Code, page2.Body.String())
	}
	var second struct {
		Users           []map[string]any `json:"Users"`
		PaginationToken string           `json:"PaginationToken"`
	}
	if err := json.Unmarshal(page2.Body.Bytes(), &second); err != nil {
		t.Fatalf("decode page2: %v", err)
	}
	if len(second.Users) != 1 || second.PaginationToken != "" {
		t.Fatalf("page2: users=%d token=%q", len(second.Users), second.PaginationToken)
	}
}
