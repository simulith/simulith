package cognito

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

func createPublicAuthPool(t *testing.T, h *Handler) (poolID, clientID string) {
	t.Helper()
	poolRec := httptest.NewRecorder()
	h.ServeOperation(poolRec, contracts.Operation{Name: "CreateUserPool", Protocol: contracts.JSONProtocol11},
		[]byte(`{"PoolName":"public-pool","AdminCreateUserConfig":{"AllowAdminCreateUserOnly":false}}`))
	var poolOut struct {
		UserPool struct {
			Id string `json:"Id"`
		} `json:"UserPool"`
	}
	if err := json.Unmarshal(poolRec.Body.Bytes(), &poolOut); err != nil {
		t.Fatal(err)
	}
	clientRec := httptest.NewRecorder()
	h.ServeOperation(clientRec, contracts.Operation{Name: "CreateUserPoolClient", Protocol: contracts.JSONProtocol11},
		[]byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","ClientName":"app","ExplicitAuthFlows":["ALLOW_USER_PASSWORD_AUTH"]}`))
	var clientOut struct {
		UserPoolClient struct {
			ClientId string `json:"ClientId"`
		} `json:"UserPoolClient"`
	}
	if err := json.Unmarshal(clientRec.Body.Bytes(), &clientOut); err != nil {
		t.Fatal(err)
	}
	return poolOut.UserPool.Id, clientOut.UserPoolClient.ClientId
}

func TestSignUp_ConfirmSignUp_InitiateAuth(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	poolID, clientID := createPublicAuthPool(t, h)

	signUpRec := httptest.NewRecorder()
	h.ServeOperation(signUpRec, contracts.Operation{Name: "SignUp", Protocol: contracts.JSONProtocol11},
		[]byte(`{"ClientId":"`+clientID+`","Username":"alice","Password":"Secret123!","UserAttributes":[{"Name":"email","Value":"alice@example.com"}]}`))
	if signUpRec.Code != http.StatusOK {
		t.Fatalf("SignUp status=%d body=%s", signUpRec.Code, signUpRec.Body.String())
	}
	var signUpOut struct {
		UserConfirmed bool   `json:"UserConfirmed"`
		UserSub       string `json:"UserSub"`
	}
	if err := json.Unmarshal(signUpRec.Body.Bytes(), &signUpOut); err != nil {
		t.Fatal(err)
	}
	if signUpOut.UserConfirmed || signUpOut.UserSub == "" {
		t.Fatalf("unexpected SignUp response: %+v", signUpOut)
	}

	code := h.peekCode(poolID, "alice", codePurposeSignUp)
	if code == "" {
		t.Fatal("expected signup confirmation code")
	}

	authBeforeRec := httptest.NewRecorder()
	authBeforeBody, _ := json.Marshal(map[string]any{
		"ClientId": clientID,
		"AuthFlow": "USER_PASSWORD_AUTH",
		"AuthParameters": map[string]string{
			"USERNAME": "alice",
			"PASSWORD": "Secret123!",
		},
	})
	h.ServeOperation(authBeforeRec, contracts.Operation{Name: "InitiateAuth", Protocol: contracts.JSONProtocol11}, authBeforeBody)
	if authBeforeRec.Code == http.StatusOK {
		t.Fatalf("InitiateAuth should fail for UNCONFIRMED user")
	}

	confirmRec := httptest.NewRecorder()
	h.ServeOperation(confirmRec, contracts.Operation{Name: "ConfirmSignUp", Protocol: contracts.JSONProtocol11},
		[]byte(`{"ClientId":"`+clientID+`","Username":"alice","ConfirmationCode":"`+code+`"}`))
	if confirmRec.Code != http.StatusOK {
		t.Fatalf("ConfirmSignUp status=%d body=%s", confirmRec.Code, confirmRec.Body.String())
	}

	authRec := httptest.NewRecorder()
	h.ServeOperation(authRec, contracts.Operation{Name: "InitiateAuth", Protocol: contracts.JSONProtocol11}, authBeforeBody)
	if authRec.Code != http.StatusOK {
		t.Fatalf("InitiateAuth status=%d body=%s", authRec.Code, authRec.Body.String())
	}
}

func TestForgotPassword_ConfirmForgotPassword(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	poolID, clientID := createPublicAuthPool(t, h)

	signUpRec := httptest.NewRecorder()
	h.ServeOperation(signUpRec, contracts.Operation{Name: "SignUp", Protocol: contracts.JSONProtocol11},
		[]byte(`{"ClientId":"`+clientID+`","Username":"bob","Password":"OldSecret123!","UserAttributes":[{"Name":"email","Value":"bob@example.com"}]}`))
	if signUpRec.Code != http.StatusOK {
		t.Fatalf("SignUp status=%d body=%s", signUpRec.Code, signUpRec.Body.String())
	}
	code := h.peekCode(poolID, "bob", codePurposeSignUp)
	confirmRec := httptest.NewRecorder()
	h.ServeOperation(confirmRec, contracts.Operation{Name: "ConfirmSignUp", Protocol: contracts.JSONProtocol11},
		[]byte(`{"ClientId":"`+clientID+`","Username":"bob","ConfirmationCode":"`+code+`"}`))
	if confirmRec.Code != http.StatusOK {
		t.Fatalf("ConfirmSignUp status=%d body=%s", confirmRec.Code, confirmRec.Body.String())
	}

	forgotRec := httptest.NewRecorder()
	h.ServeOperation(forgotRec, contracts.Operation{Name: "ForgotPassword", Protocol: contracts.JSONProtocol11},
		[]byte(`{"ClientId":"`+clientID+`","Username":"bob"}`))
	if forgotRec.Code != http.StatusOK {
		t.Fatalf("ForgotPassword status=%d body=%s", forgotRec.Code, forgotRec.Body.String())
	}
	resetCode := h.peekCode(poolID, "bob", codePurposeReset)
	if resetCode == "" {
		t.Fatal("expected reset confirmation code")
	}

	confirmForgotRec := httptest.NewRecorder()
	h.ServeOperation(confirmForgotRec, contracts.Operation{Name: "ConfirmForgotPassword", Protocol: contracts.JSONProtocol11},
		[]byte(`{"ClientId":"`+clientID+`","Username":"bob","ConfirmationCode":"`+resetCode+`","Password":"NewSecret123!"}`))
	if confirmForgotRec.Code != http.StatusOK {
		t.Fatalf("ConfirmForgotPassword status=%d body=%s", confirmForgotRec.Code, confirmForgotRec.Body.String())
	}

	authOld, _ := json.Marshal(map[string]any{
		"ClientId": clientID, "AuthFlow": "USER_PASSWORD_AUTH",
		"AuthParameters": map[string]string{"USERNAME": "bob", "PASSWORD": "OldSecret123!"},
	})
	oldRec := httptest.NewRecorder()
	h.ServeOperation(oldRec, contracts.Operation{Name: "InitiateAuth", Protocol: contracts.JSONProtocol11}, authOld)
	if oldRec.Code == http.StatusOK {
		t.Fatal("old password should not authenticate")
	}

	authNew, _ := json.Marshal(map[string]any{
		"ClientId": clientID, "AuthFlow": "USER_PASSWORD_AUTH",
		"AuthParameters": map[string]string{"USERNAME": "bob", "PASSWORD": "NewSecret123!"},
	})
	newRec := httptest.NewRecorder()
	h.ServeOperation(newRec, contracts.Operation{Name: "InitiateAuth", Protocol: contracts.JSONProtocol11}, authNew)
	if newRec.Code != http.StatusOK {
		t.Fatalf("InitiateAuth with new password status=%d body=%s", newRec.Code, newRec.Body.String())
	}
}

func TestChangePassword(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	_, clientID := createPublicAuthPool(t, h)

	h.ServeOperation(httptest.NewRecorder(), contracts.Operation{Name: "SignUp", Protocol: contracts.JSONProtocol11},
		[]byte(`{"ClientId":"`+clientID+`","Username":"carol","Password":"Secret123!","UserAttributes":[{"Name":"email","Value":"carol@example.com"}]}`))
	poolRec := httptest.NewRecorder()
	h.ServeOperation(poolRec, contracts.Operation{Name: "ListUserPools", Protocol: contracts.JSONProtocol11}, []byte(`{}`))
	var pools struct {
		UserPools []struct {
			Id string `json:"Id"`
		} `json:"UserPools"`
	}
	_ = json.Unmarshal(poolRec.Body.Bytes(), &pools)
	poolID := pools.UserPools[0].Id
	code := h.peekCode(poolID, "carol", codePurposeSignUp)
	h.ServeOperation(httptest.NewRecorder(), contracts.Operation{Name: "ConfirmSignUp", Protocol: contracts.JSONProtocol11},
		[]byte(`{"ClientId":"`+clientID+`","Username":"carol","ConfirmationCode":"`+code+`"}`))

	authBody, _ := json.Marshal(map[string]any{
		"ClientId": clientID, "AuthFlow": "USER_PASSWORD_AUTH",
		"AuthParameters": map[string]string{"USERNAME": "carol", "PASSWORD": "Secret123!"},
	})
	authRec := httptest.NewRecorder()
	h.ServeOperation(authRec, contracts.Operation{Name: "InitiateAuth", Protocol: contracts.JSONProtocol11}, authBody)
	var authOut struct {
		AuthenticationResult struct {
			AccessToken string `json:"AccessToken"`
		} `json:"AuthenticationResult"`
	}
	if err := json.Unmarshal(authRec.Body.Bytes(), &authOut); err != nil {
		t.Fatal(err)
	}

	changeRec := httptest.NewRecorder()
	changeBody, _ := json.Marshal(map[string]any{
		"AccessToken":      authOut.AuthenticationResult.AccessToken,
		"PreviousPassword": "Secret123!",
		"ProposedPassword": "BetterSecret123!",
	})
	h.ServeOperation(changeRec, contracts.Operation{Name: "ChangePassword", Protocol: contracts.JSONProtocol11}, changeBody)
	if changeRec.Code != http.StatusOK {
		t.Fatalf("ChangePassword status=%d body=%s", changeRec.Code, changeRec.Body.String())
	}

	authNew, _ := json.Marshal(map[string]any{
		"ClientId": clientID, "AuthFlow": "USER_PASSWORD_AUTH",
		"AuthParameters": map[string]string{"USERNAME": "carol", "PASSWORD": "BetterSecret123!"},
	})
	newRec := httptest.NewRecorder()
	h.ServeOperation(newRec, contracts.Operation{Name: "InitiateAuth", Protocol: contracts.JSONProtocol11}, authNew)
	if newRec.Code != http.StatusOK {
		t.Fatalf("InitiateAuth after change status=%d body=%s", newRec.Code, newRec.Body.String())
	}
}

func listSESOutbox(t *testing.T, h *Handler) []state.StoredSESOutboxMessage {
	t.Helper()
	ses, ok := h.Store.(state.SESStore)
	if !ok {
		t.Fatal("store does not implement SESStore")
	}
	msgs, err := ses.ListOutboxMessages(context.Background(), 20)
	if err != nil {
		t.Fatalf("ListOutboxMessages: %v", err)
	}
	return msgs
}

func TestSignUp_WritesVerificationEmailToSESOutbox(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	poolID, clientID := createPublicAuthPool(t, h)

	signUpRec := httptest.NewRecorder()
	h.ServeOperation(signUpRec, contracts.Operation{Name: "SignUp", Protocol: contracts.JSONProtocol11},
		[]byte(`{"ClientId":"`+clientID+`","Username":"dev@example.com","Password":"Secret123!","UserAttributes":[{"Name":"email","Value":"dev@example.com"}]}`))
	if signUpRec.Code != http.StatusOK {
		t.Fatalf("SignUp status=%d body=%s", signUpRec.Code, signUpRec.Body.String())
	}

	code := h.peekCode(poolID, "dev@example.com", codePurposeSignUp)
	if code == "" {
		t.Fatal("expected signup confirmation code")
	}

	msgs := listSESOutbox(t, h)
	var found bool
	for _, m := range msgs {
		if strings.Contains(m.Destinations, "dev@example.com") && strings.Contains(m.TextBody, code) {
			found = true
			if m.Subject == "" || m.Source != defaultVerificationEmailSource {
				t.Fatalf("unexpected outbox metadata: subject=%q source=%q", m.Subject, m.Source)
			}
			break
		}
	}
	if !found {
		t.Fatalf("no outbox message with signup code; msgs=%d", len(msgs))
	}
}

func TestForgotPassword_WritesResetEmailToSESOutbox(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	poolID, clientID := createPublicAuthPool(t, h)

	h.ServeOperation(httptest.NewRecorder(), contracts.Operation{Name: "SignUp", Protocol: contracts.JSONProtocol11},
		[]byte(`{"ClientId":"`+clientID+`","Username":"reset@example.com","Password":"Secret123!","UserAttributes":[{"Name":"email","Value":"reset@example.com"}]}`))
	signUpCode := h.peekCode(poolID, "reset@example.com", codePurposeSignUp)
	h.ServeOperation(httptest.NewRecorder(), contracts.Operation{Name: "ConfirmSignUp", Protocol: contracts.JSONProtocol11},
		[]byte(`{"ClientId":"`+clientID+`","Username":"reset@example.com","ConfirmationCode":"`+signUpCode+`"}`))

	before := len(listSESOutbox(t, h))

	forgotRec := httptest.NewRecorder()
	h.ServeOperation(forgotRec, contracts.Operation{Name: "ForgotPassword", Protocol: contracts.JSONProtocol11},
		[]byte(`{"ClientId":"`+clientID+`","Username":"reset@example.com"}`))
	if forgotRec.Code != http.StatusOK {
		t.Fatalf("ForgotPassword status=%d body=%s", forgotRec.Code, forgotRec.Body.String())
	}

	resetCode := h.peekCode(poolID, "reset@example.com", codePurposeReset)
	msgs := listSESOutbox(t, h)
	if len(msgs) <= before {
		t.Fatal("expected additional outbox message after ForgotPassword")
	}
	var found bool
	for _, m := range msgs {
		if strings.Contains(m.Destinations, "reset@example.com") && strings.Contains(m.TextBody, resetCode) &&
			strings.Contains(m.Subject, "reset") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("no outbox message with reset code %q", resetCode)
	}
}
