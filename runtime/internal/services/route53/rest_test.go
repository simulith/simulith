package route53

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRoute53_restGetListDeleteHostedZone(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	createReq := httptest.NewRequest(http.MethodPost, route53APIPrefix, strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<CreateHostedZoneRequest xmlns="https://route53.amazonaws.com/doc/2013-04-01/">
  <Name>tf.example.com</Name>
  <CallerReference>tf-green-path</CallerReference>
</CreateHostedZoneRequest>`))
	createReq.Header.Set("Content-Type", "text/xml")
	createRec := httptest.NewRecorder()
	h.ServeREST(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	if !strings.Contains(createRec.Body.String(), "<HostedZone>") {
		t.Fatalf("unexpected create body: %s", createRec.Body.String())
	}
	if !strings.Contains(createRec.Body.String(), "<NameServer>") {
		t.Fatalf("expected NameServer elements in delegation set: %s", createRec.Body.String())
	}
	zoneID := extractXMLTag(createRec.Body.String(), "Id")
	zoneID = strings.TrimPrefix(zoneID, "/hostedzone/")
	if zoneID == "" {
		t.Fatalf("missing zone id in %s", createRec.Body.String())
	}

	changeReq := httptest.NewRequest(http.MethodPost, route53APIPrefix+"/"+zoneID+"/rrset", strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<ChangeResourceRecordSetsRequest xmlns="https://route53.amazonaws.com/doc/2013-04-01/">
  <ChangeBatch>
    <Changes>
      <Change>
        <Action>CREATE</Action>
        <ResourceRecordSet>
          <Name>www.tf.example.com</Name>
          <Type>A</Type>
          <TTL>300</TTL>
          <ResourceRecords><ResourceRecord><Value>203.0.113.55</Value></ResourceRecord></ResourceRecords>
        </ResourceRecordSet>
      </Change>
    </Changes>
  </ChangeBatch>
</ChangeResourceRecordSetsRequest>`))
	changeReq.Header.Set("Content-Type", "text/xml")
	changeRec := httptest.NewRecorder()
	h.ServeREST(changeRec, changeReq)
	if changeRec.Code != http.StatusOK {
		t.Fatalf("change status=%d body=%s", changeRec.Code, changeRec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, route53APIPrefix+"/"+zoneID, nil)
	getRec := httptest.NewRecorder()
	h.ServeREST(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status=%d body=%s", getRec.Code, getRec.Body.String())
	}
	if !strings.Contains(getRec.Body.String(), "tf.example.com") {
		t.Fatalf("unexpected get body: %s", getRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, route53APIPrefix+"/"+zoneID+"/rrset", nil)
	listRec := httptest.NewRecorder()
	h.ServeREST(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list rrsets status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), "203.0.113.55") {
		t.Fatalf("unexpected list body: %s", listRec.Body.String())
	}

	delZoneReq := httptest.NewRequest(http.MethodDelete, route53APIPrefix+"/"+zoneID, nil)
	delZoneRec := httptest.NewRecorder()
	h.ServeREST(delZoneRec, delZoneReq)
	if delZoneRec.Code == http.StatusOK {
		t.Fatalf("expected delete zone to fail while records remain, got 200")
	}

	delRecordReq := httptest.NewRequest(http.MethodPost, route53APIPrefix+"/"+zoneID+"/rrset", strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<ChangeResourceRecordSetsRequest xmlns="https://route53.amazonaws.com/doc/2013-04-01/">
  <ChangeBatch>
    <Changes>
      <Change>
        <Action>DELETE</Action>
        <ResourceRecordSet>
          <Name>www.tf.example.com</Name>
          <Type>A</Type>
        </ResourceRecordSet>
      </Change>
    </Changes>
  </ChangeBatch>
</ChangeResourceRecordSetsRequest>`))
	delRecordReq.Header.Set("Content-Type", "text/xml")
	delRecordRec := httptest.NewRecorder()
	h.ServeREST(delRecordRec, delRecordReq)
	if delRecordRec.Code != http.StatusOK {
		t.Fatalf("delete record status=%d body=%s", delRecordRec.Code, delRecordRec.Body.String())
	}

	delZoneRec2 := httptest.NewRecorder()
	h.ServeREST(delZoneRec2, delZoneReq)
	if delZoneRec2.Code != http.StatusOK {
		t.Fatalf("delete zone status=%d body=%s", delZoneRec2.Code, delZoneRec2.Body.String())
	}

	changeID := extractXMLTag(createRec.Body.String(), "Id")
	if changeID == "" {
		changeID = extractXMLTag(changeRec.Body.String(), "Id")
	}
	changeID = strings.TrimPrefix(changeID, "/change/")
	if changeID != "" {
		getChangeReq := httptest.NewRequest(http.MethodGet, route53ChangePrefix+"/"+changeID, nil)
		getChangeRec := httptest.NewRecorder()
		h.ServeREST(getChangeRec, getChangeReq)
		if getChangeRec.Code != http.StatusOK {
			t.Fatalf("get change status=%d body=%s", getChangeRec.Code, getChangeRec.Body.String())
		}
		if !strings.Contains(getChangeRec.Body.String(), "INSYNC") {
			t.Fatalf("expected INSYNC change status: %s", getChangeRec.Body.String())
		}
	}
}

func extractXMLTag(body, tag string) string {
	open := "<" + tag + ">"
	close := "</" + tag + ">"
	start := strings.Index(body, open)
	if start < 0 {
		return ""
	}
	start += len(open)
	end := strings.Index(body[start:], close)
	if end < 0 {
		return ""
	}
	return body[start : start+end]
}