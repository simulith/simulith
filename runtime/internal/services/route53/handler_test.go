package route53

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

func TestRoute53_createListChangeRecordSets(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	createOp := contracts.Operation{Name: "CreateHostedZone", Protocol: contracts.JSONProtocol11}
	createRec := httptest.NewRecorder()
	h.ServeOperation(createRec, createOp, []byte(`{
		"Name":"demo.example.com",
		"CallerReference":"demoapp-web-zone",
		"HostedZoneConfig":{"Comment":"demo web zone"}
	}`))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateHostedZone status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		HostedZone struct {
			Id   string `json:"Id"`
			Name string `json:"Name"`
		} `json:"HostedZone"`
		ChangeInfo struct {
			Status string `json:"Status"`
		} `json:"ChangeInfo"`
		DelegationSet struct {
			NameServers []string `json:"NameServers"`
		} `json:"DelegationSet"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.HostedZone.Id == "" || created.HostedZone.Name != "demo.example.com." {
		t.Fatalf("unexpected create zone: %+v", created.HostedZone)
	}
	if created.ChangeInfo.Status != "INSYNC" || len(created.DelegationSet.NameServers) != 4 {
		t.Fatalf("unexpected create response: %+v", created)
	}

	listRec := httptest.NewRecorder()
	listOp := contracts.Operation{Name: "ListHostedZones", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(listRec, listOp, []byte(`{}`))
	if listRec.Code != http.StatusOK {
		t.Fatalf("ListHostedZones status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	var listed struct {
		HostedZones []struct {
			Id   string `json:"Id"`
			Name string `json:"Name"`
		} `json:"HostedZones"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listed.HostedZones) != 1 || listed.HostedZones[0].Name != "demo.example.com." {
		t.Fatalf("unexpected list: %+v", listed.HostedZones)
	}

	changeRec := httptest.NewRecorder()
	changeOp := contracts.Operation{Name: "ChangeResourceRecordSets", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(changeRec, changeOp, []byte(`{
		"HostedZoneId":"`+created.HostedZone.Id+`",
		"ChangeBatch":{
			"Changes":[
				{
					"Action":"CREATE",
					"ResourceRecordSet":{
						"Name":"www.demo.example.com",
						"Type":"A",
						"TTL":300,
						"ResourceRecords":[{"Value":"203.0.113.10"}]
					}
				},
				{
					"Action":"UPSERT",
					"ResourceRecordSet":{
						"Name":"cdn.demo.example.com",
						"Type":"CNAME",
						"TTL":300,
						"ResourceRecords":[{"Value":"d111111abcdef8.cloudfront.net"}]
					}
				}
			]
		}
	}`))
	if changeRec.Code != http.StatusOK {
		t.Fatalf("ChangeResourceRecordSets status=%d body=%s", changeRec.Code, changeRec.Body.String())
	}
	var changed struct {
		ChangeInfo struct {
			Status string `json:"Status"`
		} `json:"ChangeInfo"`
	}
	if err := json.Unmarshal(changeRec.Body.Bytes(), &changed); err != nil {
		t.Fatalf("decode change: %v", err)
	}
	if changed.ChangeInfo.Status != "INSYNC" {
		t.Fatalf("unexpected change status: %+v", changed.ChangeInfo)
	}

	idempotentRec := httptest.NewRecorder()
	h.ServeOperation(idempotentRec, createOp, []byte(`{
		"Name":"demo.example.com",
		"CallerReference":"demoapp-web-zone"
	}`))
	if idempotentRec.Code != http.StatusOK {
		t.Fatalf("idempotent CreateHostedZone status=%d body=%s", idempotentRec.Code, idempotentRec.Body.String())
	}
	var idempotent struct {
		HostedZone struct {
			Id string `json:"Id"`
		} `json:"HostedZone"`
	}
	if err := json.Unmarshal(idempotentRec.Body.Bytes(), &idempotent); err != nil {
		t.Fatalf("decode idempotent create: %v", err)
	}
	if idempotent.HostedZone.Id != created.HostedZone.Id {
		t.Fatalf("idempotent zone id = %q want %q", idempotent.HostedZone.Id, created.HostedZone.Id)
	}

	getRec := httptest.NewRecorder()
	getOp := contracts.Operation{Name: "GetHostedZone", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(getRec, getOp, []byte(`{"Id":"`+created.HostedZone.Id+`"}`))
	if getRec.Code != http.StatusOK {
		t.Fatalf("GetHostedZone status=%d body=%s", getRec.Code, getRec.Body.String())
	}

	listRRRec := httptest.NewRecorder()
	listRROp := contracts.Operation{Name: "ListResourceRecordSets", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(listRRRec, listRROp, []byte(`{"HostedZoneId":"`+created.HostedZone.Id+`"}`))
	if listRRRec.Code != http.StatusOK {
		t.Fatalf("ListResourceRecordSets status=%d body=%s", listRRRec.Code, listRRRec.Body.String())
	}
	var listedRR struct {
		ResourceRecordSets []struct {
			Name string `json:"Name"`
			Type string `json:"Type"`
		} `json:"ResourceRecordSets"`
	}
	if err := json.Unmarshal(listRRRec.Body.Bytes(), &listedRR); err != nil {
		t.Fatalf("decode list rrsets: %v", err)
	}
	if len(listedRR.ResourceRecordSets) != 2 {
		t.Fatalf("expected 2 record sets, got %+v", listedRR.ResourceRecordSets)
	}

	for _, rr := range []struct{ name, typ string }{
		{"www.demo.example.com", "A"},
		{"cdn.demo.example.com", "CNAME"},
	} {
		delChangeRec := httptest.NewRecorder()
		delChangeOp := contracts.Operation{Name: "ChangeResourceRecordSets", Protocol: contracts.JSONProtocol11}
		h.ServeOperation(delChangeRec, delChangeOp, []byte(`{
			"HostedZoneId":"`+created.HostedZone.Id+`",
			"ChangeBatch":{"Changes":[{
				"Action":"DELETE",
				"ResourceRecordSet":{"Name":"`+rr.name+`","Type":"`+rr.typ+`"}
			}]}
		}`))
		if delChangeRec.Code != http.StatusOK {
			t.Fatalf("delete record %s status=%d body=%s", rr.name, delChangeRec.Code, delChangeRec.Body.String())
		}
	}

	delZoneRec := httptest.NewRecorder()
	delZoneOp := contracts.Operation{Name: "DeleteHostedZone", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(delZoneRec, delZoneOp, []byte(`{"Id":"`+created.HostedZone.Id+`"}`))
	if delZoneRec.Code != http.StatusOK {
		t.Fatalf("DeleteHostedZone status=%d body=%s", delZoneRec.Code, delZoneRec.Body.String())
	}
}

func TestRoute53_changeRecordSetsRejectsUnsupportedType(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	createRec := httptest.NewRecorder()
	createOp := contracts.Operation{Name: "CreateHostedZone", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(createRec, createOp, []byte(`{
		"Name":"reject.example.com",
		"CallerReference":"reject-zone"
	}`))
	var created struct {
		HostedZone struct {
			Id string `json:"Id"`
		} `json:"HostedZone"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	changeRec := httptest.NewRecorder()
	changeOp := contracts.Operation{Name: "ChangeResourceRecordSets", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(changeRec, changeOp, []byte(`{
		"HostedZoneId":"`+created.HostedZone.Id+`",
		"ChangeBatch":{
			"Changes":[{
				"Action":"CREATE",
				"ResourceRecordSet":{
					"Name":"txt.reject.example.com",
					"Type":"TXT",
					"TTL":300,
					"ResourceRecords":[{"Value":"hello"}]
				}
			}]
		}
	}`))
	if changeRec.Code != http.StatusBadRequest {
		t.Fatalf("unsupported type status=%d want 400 body=%s", changeRec.Code, changeRec.Body.String())
	}
}

func TestHandler_changeResourceRecordSets_aliasA(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	createRec := httptest.NewRecorder()
	createOp := contracts.Operation{Name: "CreateHostedZone", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(createRec, createOp, []byte(`{
		"Name":"alias.example.com",
		"CallerReference":"alias-zone"
	}`))
	var created struct {
		HostedZone struct {
			Id string `json:"Id"`
		} `json:"HostedZone"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	changeRec := httptest.NewRecorder()
	changeOp := contracts.Operation{Name: "ChangeResourceRecordSets", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(changeRec, changeOp, []byte(`{
		"HostedZoneId":"`+created.HostedZone.Id+`",
		"ChangeBatch":{
			"Changes":[{
				"Action":"CREATE",
				"ResourceRecordSet":{
					"Name":"alias.example.com",
					"Type":"A",
					"AliasTarget":{
						"HostedZoneId":"Z2FDTNDATAQYW2",
						"DNSName":"d111111abcdef8.cloudfront.net",
						"EvaluateTargetHealth":false
					}
				}
			}]
		}
	}`))
	if changeRec.Code != http.StatusOK {
		t.Fatalf("ChangeResourceRecordSets status=%d body=%s", changeRec.Code, changeRec.Body.String())
	}

	listRec := httptest.NewRecorder()
	listOp := contracts.Operation{Name: "ListResourceRecordSets", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(listRec, listOp, []byte(`{"HostedZoneId":"`+created.HostedZone.Id+`"}`))
	if listRec.Code != http.StatusOK {
		t.Fatalf("ListResourceRecordSets status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), "AliasTarget") {
		t.Fatalf("expected AliasTarget in list body=%s", listRec.Body.String())
	}
}
