package cognito

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/contracts"
)

type stubLambdaInvoker struct {
	calls []stubLambdaCall
	fn    func(functionName string, event []byte) (payload []byte, functionError string, err error)
}

type stubLambdaCall struct {
	FunctionName string
	Event        []byte
}

func (s *stubLambdaInvoker) InvokeSync(_ context.Context, functionName string, event []byte) ([]byte, string, error) {
	s.calls = append(s.calls, stubLambdaCall{FunctionName: functionName, Event: append([]byte(nil), event...)})
	if s.fn != nil {
		return s.fn(functionName, event)
	}
	return event, "", nil
}

func TestPreSignUpAdminCreateUser_invokesLambdaAndAutoConfirms(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	lambda := &stubLambdaInvoker{
		fn: func(functionName string, event []byte) ([]byte, string, error) {
			switch functionName {
			case "pre-sign-up":
				var ev preSignUpEvent
				if err := json.Unmarshal(event, &ev); err != nil {
					return nil, "", err
				}
				if ev.TriggerSource != "PreSignUp_AdminCreateUser" || ev.UserName != "alice" {
					t.Fatalf("event: %+v", ev)
				}
				ev.Response.AutoConfirmUser = true
				ev.Response.AutoVerifyEmail = true
				out, err := json.Marshal(ev)
				return out, "", err
			case "post-confirmation":
				return event, "", nil
			default:
				t.Fatalf("unexpected function=%s", functionName)
				return nil, "", nil
			}
		},
	}
	h.Lambda = lambda

	poolRec := httptest.NewRecorder()
	h.ServeOperation(poolRec, contracts.Operation{Name: "CreateUserPool", Protocol: contracts.JSONProtocol11},
		[]byte(`{"PoolName":"triggers","LambdaConfig":{"PreSignUp":"pre-sign-up","PostConfirmation":"post-confirmation"}}`))
	var poolOut struct {
		UserPool struct {
			Id string `json:"Id"`
		} `json:"UserPool"`
	}
	_ = json.Unmarshal(poolRec.Body.Bytes(), &poolOut)

	createRec := httptest.NewRecorder()
	h.ServeOperation(createRec, contracts.Operation{Name: "AdminCreateUser", Protocol: contracts.JSONProtocol11},
		[]byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","Username":"alice","UserAttributes":[{"Name":"email","Value":"alice@example.com"}]}`))
	if createRec.Code != http.StatusOK {
		t.Fatalf("AdminCreateUser status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	if len(lambda.calls) != 2 {
		t.Fatalf("calls=%d want 2 (PreSignUp + PostConfirmation)", len(lambda.calls))
	}
	if lambda.calls[0].FunctionName != "pre-sign-up" {
		t.Fatalf("first call=%s", lambda.calls[0].FunctionName)
	}
	if lambda.calls[1].FunctionName != "post-confirmation" {
		t.Fatalf("second call=%s", lambda.calls[1].FunctionName)
	}
	var postEv postConfirmationEvent
	if err := json.Unmarshal(lambda.calls[1].Event, &postEv); err != nil {
		t.Fatal(err)
	}
	if postEv.TriggerSource != "PostConfirmation_ConfirmSignUp" {
		t.Fatalf("post trigger source=%s", postEv.TriggerSource)
	}

	user, err := h.Store.GetUser(t.Context(), poolOut.UserPool.Id, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if user.UserStatus != "CONFIRMED" {
		t.Fatalf("status=%s", user.UserStatus)
	}
	if !strings.Contains(user.AttributesJSON, `"email_verified"`) {
		t.Fatalf("attrs=%s", user.AttributesJSON)
	}
}

func TestPreSignUpAdminCreateUser_lambdaErrorRejectsUser(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	h.Lambda = &stubLambdaInvoker{
		fn: func(string, []byte) ([]byte, string, error) {
			return nil, "user rejected", nil
		},
	}

	poolRec := httptest.NewRecorder()
	h.ServeOperation(poolRec, contracts.Operation{Name: "CreateUserPool", Protocol: contracts.JSONProtocol11},
		[]byte(`{"PoolName":"triggers","LambdaConfig":{"PreSignUp":"pre-sign-up"}}`))
	var poolOut struct {
		UserPool struct {
			Id string `json:"Id"`
		} `json:"UserPool"`
	}
	_ = json.Unmarshal(poolRec.Body.Bytes(), &poolOut)

	createRec := httptest.NewRecorder()
	h.ServeOperation(createRec, contracts.Operation{Name: "AdminCreateUser", Protocol: contracts.JSONProtocol11},
		[]byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","Username":"bob"}`))
	if createRec.Code == http.StatusOK {
		t.Fatalf("expected failure, body=%s", createRec.Body.String())
	}
	if !strings.Contains(createRec.Body.String(), "UserLambdaValidationException") {
		t.Fatalf("body=%s", createRec.Body.String())
	}
	if _, err := h.Store.GetUser(t.Context(), poolOut.UserPool.Id, "bob"); err == nil {
		t.Fatal("expected user not created")
	}
}

func TestPostConfirmation_onAdminConfirmSignUp(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	lambda := &stubLambdaInvoker{}
	h.Lambda = lambda

	poolRec := httptest.NewRecorder()
	h.ServeOperation(poolRec, contracts.Operation{Name: "CreateUserPool", Protocol: contracts.JSONProtocol11},
		[]byte(`{"PoolName":"triggers","LambdaConfig":{"PostConfirmation":"post-confirmation"}}`))
	var poolOut struct {
		UserPool struct {
			Id string `json:"Id"`
		} `json:"UserPool"`
	}
	_ = json.Unmarshal(poolRec.Body.Bytes(), &poolOut)

	createRec := httptest.NewRecorder()
	h.ServeOperation(createRec, contracts.Operation{Name: "AdminCreateUser", Protocol: contracts.JSONProtocol11},
		[]byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","Username":"carol"}`))
	if createRec.Code != http.StatusOK {
		t.Fatalf("create status=%d", createRec.Code)
	}

	confirmRec := httptest.NewRecorder()
	h.ServeOperation(confirmRec, contracts.Operation{Name: "AdminConfirmSignUp", Protocol: contracts.JSONProtocol11},
		[]byte(`{"UserPoolId":"`+poolOut.UserPool.Id+`","Username":"carol"}`))
	if confirmRec.Code != http.StatusOK {
		t.Fatalf("confirm status=%d body=%s", confirmRec.Code, confirmRec.Body.String())
	}
	if len(lambda.calls) != 1 || lambda.calls[0].FunctionName != "post-confirmation" {
		t.Fatalf("calls=%+v", lambda.calls)
	}
}
