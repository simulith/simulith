package cognito

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	cognitosrp "github.com/alexrudd/cognito-srp/v4"
	"github.com/simulith/simulith/runtime/internal/contracts"
)

func TestInitiateAuth_USER_SRP_AUTH_respondToAuthChallenge(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	poolRec := httptest.NewRecorder()
	h.ServeOperation(poolRec, contracts.Operation{Name: "CreateUserPool", Protocol: contracts.JSONProtocol11},
		[]byte(`{"PoolName":"srp-pool"}`))
	var poolOut struct {
		UserPool struct {
			Id string `json:"Id"`
		} `json:"UserPool"`
	}
	_ = json.Unmarshal(poolRec.Body.Bytes(), &poolOut)

	clientRec := httptest.NewRecorder()
	h.ServeOperation(clientRec, contracts.Operation{Name: "CreateUserPoolClient", Protocol: contracts.JSONProtocol11},
		[]byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","ClientName":"app","ExplicitAuthFlows":["ALLOW_USER_SRP_AUTH","ALLOW_USER_PASSWORD_AUTH"]}`))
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

	csrp, err := cognitosrp.NewCognitoSRP("alice", "Secret123!", poolOut.UserPool.Id, clientOut.UserPoolClient.ClientId, nil)
	if err != nil {
		t.Fatal(err)
	}
	initBody, _ := json.Marshal(map[string]any{
		"ClientId":       clientOut.UserPoolClient.ClientId,
		"AuthFlow":       "USER_SRP_AUTH",
		"AuthParameters": csrp.GetAuthParams(),
	})
	initRec := httptest.NewRecorder()
	h.ServeOperation(initRec, contracts.Operation{Name: "InitiateAuth", Protocol: contracts.JSONProtocol11}, initBody)
	if initRec.Code != http.StatusOK {
		t.Fatalf("InitiateAuth status=%d body=%s", initRec.Code, initRec.Body.String())
	}
	var initOut struct {
		ChallengeName       string            `json:"ChallengeName"`
		Session             string            `json:"Session"`
		ChallengeParameters map[string]string `json:"ChallengeParameters"`
	}
	if err := json.Unmarshal(initRec.Body.Bytes(), &initOut); err != nil {
		t.Fatal(err)
	}
	if initOut.ChallengeName != "PASSWORD_VERIFIER" || initOut.Session == "" {
		t.Fatalf("unexpected initiate auth response: %+v", initOut)
	}

	challengeResponses, err := csrp.PasswordVerifierChallenge(initOut.ChallengeParameters, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	respBody, _ := json.Marshal(map[string]any{
		"ClientId":           clientOut.UserPoolClient.ClientId,
		"ChallengeName":      "PASSWORD_VERIFIER",
		"Session":            initOut.Session,
		"ChallengeResponses": challengeResponses,
	})
	respRec := httptest.NewRecorder()
	h.ServeOperation(respRec, contracts.Operation{Name: "RespondToAuthChallenge", Protocol: contracts.JSONProtocol11}, respBody)
	if respRec.Code != http.StatusOK {
		t.Fatalf("RespondToAuthChallenge status=%d body=%s", respRec.Code, respRec.Body.String())
	}
	var authOut struct {
		AuthenticationResult struct {
			AccessToken string `json:"AccessToken"`
			IdToken     string `json:"IdToken"`
		} `json:"AuthenticationResult"`
	}
	if err := json.Unmarshal(respRec.Body.Bytes(), &authOut); err != nil {
		t.Fatal(err)
	}
	if authOut.AuthenticationResult.AccessToken == "" || authOut.AuthenticationResult.IdToken == "" {
		t.Fatalf("missing tokens: %+v", authOut)
	}
}

func TestInitiateAuth_USER_PASSWORD_AUTH(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	poolRec := httptest.NewRecorder()
	h.ServeOperation(poolRec, contracts.Operation{Name: "CreateUserPool", Protocol: contracts.JSONProtocol11},
		[]byte(`{"PoolName":"pwd-pool"}`))
	var poolOut struct {
		UserPool struct {
			Id string `json:"Id"`
		} `json:"UserPool"`
	}
	_ = json.Unmarshal(poolRec.Body.Bytes(), &poolOut)

	clientRec := httptest.NewRecorder()
	h.ServeOperation(clientRec, contracts.Operation{Name: "CreateUserPoolClient", Protocol: contracts.JSONProtocol11},
		[]byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","ClientName":"app","ExplicitAuthFlows":["ALLOW_USER_PASSWORD_AUTH"]}`))
	var clientOut struct {
		UserPoolClient struct {
			ClientId string `json:"ClientId"`
		} `json:"UserPoolClient"`
	}
	_ = json.Unmarshal(clientRec.Body.Bytes(), &clientOut)

	h.ServeOperation(httptest.NewRecorder(), contracts.Operation{Name: "AdminCreateUser", Protocol: contracts.JSONProtocol11},
		[]byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","Username":"bob"}`))
	h.ServeOperation(httptest.NewRecorder(), contracts.Operation{Name: "AdminSetUserPassword", Protocol: contracts.JSONProtocol11},
		[]byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","Username":"bob","Password":"Secret123!","Permanent":true}`))

	authBody, _ := json.Marshal(map[string]any{
		"ClientId":   clientOut.UserPoolClient.ClientId,
		"AuthFlow":   "USER_PASSWORD_AUTH",
		"AuthParameters": map[string]string{
			"USERNAME": "bob",
			"PASSWORD": "Secret123!",
		},
	})
	authRec := httptest.NewRecorder()
	h.ServeOperation(authRec, contracts.Operation{Name: "InitiateAuth", Protocol: contracts.JSONProtocol11}, authBody)
	if authRec.Code != http.StatusOK {
		t.Fatalf("InitiateAuth status=%d body=%s", authRec.Code, authRec.Body.String())
	}
}

func TestAdminGetUser_returnsUserAttributesWithSub(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	poolRec := httptest.NewRecorder()
	h.ServeOperation(poolRec, contracts.Operation{Name: "CreateUserPool", Protocol: contracts.JSONProtocol11},
		[]byte(`{"PoolName":"get-user-pool"}`))
	var poolOut struct {
		UserPool struct {
			Id string `json:"Id"`
		} `json:"UserPool"`
	}
	_ = json.Unmarshal(poolRec.Body.Bytes(), &poolOut)

	h.ServeOperation(httptest.NewRecorder(), contracts.Operation{Name: "AdminCreateUser", Protocol: contracts.JSONProtocol11},
		[]byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","Username":"carol","UserAttributes":[{"Name":"email","Value":"carol@example.com"}]}`))

	getRec := httptest.NewRecorder()
	h.ServeOperation(getRec, contracts.Operation{Name: "AdminGetUser", Protocol: contracts.JSONProtocol11},
		[]byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","Username":"carol"}`))
	if getRec.Code != http.StatusOK {
		t.Fatalf("AdminGetUser status=%d body=%s", getRec.Code, getRec.Body.String())
	}
	var out struct {
		UserAttributes []struct {
			Name  string `json:"Name"`
			Value string `json:"Value"`
		} `json:"UserAttributes"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.UserAttributes) == 0 {
		t.Fatal("expected UserAttributes")
	}
	foundSub := false
	for _, a := range out.UserAttributes {
		if a.Name == "sub" && a.Value != "" {
			foundSub = true
		}
	}
	if !foundSub {
		t.Fatalf("expected sub in UserAttributes: %+v", out.UserAttributes)
	}
}
