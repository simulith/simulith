package route53

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
)

const route53APIPrefix = "/2013-04-01/hostedzone"
const route53ChangePrefix = "/2013-04-01/change"
const route53TagsPrefix = "/2013-04-01/tags/hostedzone"

// IsRoute53RESTRequest reports whether r is a Route 53 REST (XML) API call from the AWS SDK.
func IsRoute53RESTRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	if path == route53APIPrefix {
		return r.Method == http.MethodGet || r.Method == http.MethodPost
	}
	if strings.HasPrefix(path, route53ChangePrefix+"/") {
		return r.Method == http.MethodGet
	}
	if strings.HasPrefix(path, route53TagsPrefix+"/") {
		return r.Method == http.MethodGet || r.Method == http.MethodPost
	}
	if !strings.HasPrefix(path, route53APIPrefix+"/") {
		return false
	}
	suffix := strings.TrimPrefix(path, route53APIPrefix+"/")
	if strings.HasSuffix(suffix, "/rrset") {
		return r.Method == http.MethodGet || r.Method == http.MethodPost
	}
	if !strings.Contains(suffix, "/") {
		return r.Method == http.MethodGet || r.Method == http.MethodDelete
	}
	return false
}

// Handles reports whether r should be served by the Route 53 REST handler.
func (h *Handler) Handles(r *http.Request) bool {
	return IsRoute53RESTRequest(r)
}

// ServeHTTP implements http.Handler for Route 53 REST/XML requests.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.ServeREST(w, r)
}

// ServeREST implements Route 53 REST/XML requests by bridging to the JSON handler.
func (h *Handler) ServeREST(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case path == route53APIPrefix && r.Method == http.MethodGet:
		h.serveRESTListHostedZones(w, r)
	case path == route53APIPrefix && r.Method == http.MethodPost:
		h.serveRESTCreateHostedZone(w, r)
	case strings.HasPrefix(path, route53ChangePrefix+"/") && r.Method == http.MethodGet:
		h.serveRESTGetChange(w, r)
	case strings.HasPrefix(path, route53TagsPrefix+"/"):
		resourceID := strings.TrimPrefix(path, route53TagsPrefix+"/")
		switch r.Method {
		case http.MethodGet:
			h.serveRESTListTagsForResource(w, r, resourceID)
		case http.MethodPost:
			h.serveRESTChangeTagsForResource(w, r, resourceID)
		default:
			http.NotFound(w, r)
		}
	case strings.HasPrefix(path, route53APIPrefix+"/") && strings.HasSuffix(path, "/rrset"):
		switch r.Method {
		case http.MethodGet:
			h.serveRESTListResourceRecordSets(w, r)
		case http.MethodPost:
			h.serveRESTChangeResourceRecordSets(w, r)
		default:
			http.NotFound(w, r)
		}
	default:
		zoneID := strings.TrimPrefix(path, route53APIPrefix+"/")
		if zoneID != "" && !strings.Contains(zoneID, "/") {
			switch r.Method {
			case http.MethodGet:
				h.serveRESTGetHostedZone(w, r, zoneID)
			case http.MethodDelete:
				h.serveRESTDeleteHostedZone(w, r, zoneID)
			default:
				http.NotFound(w, r)
			}
			return
		}
		http.NotFound(w, r)
	}
}

func (h *Handler) serveRESTListTagsForResource(w http.ResponseWriter, _ *http.Request, resourceID string) {
	if strings.TrimSpace(resourceID) == "" {
		writeRESTError(w, http.StatusBadRequest, "InvalidInput", "ResourceId is required")
		return
	}
	var b strings.Builder
	b.WriteString(`<ListTagsForResourceResponse xmlns="https://route53.amazonaws.com/doc/2013-04-01/">`)
	b.WriteString(`<ResourceTagSet>`)
	writeStringElement(&b, "ResourceType", "hostedzone")
	writeStringElement(&b, "ResourceId", resourceID)
	b.WriteString(`<Tags></Tags>`)
	b.WriteString(`</ResourceTagSet>`)
	b.WriteString(`</ListTagsForResourceResponse>`)
	writeRESTXML(w, []byte(b.String()))
}

func (h *Handler) serveRESTChangeTagsForResource(w http.ResponseWriter, r *http.Request, resourceID string) {
	if strings.TrimSpace(resourceID) == "" {
		writeRESTError(w, http.StatusBadRequest, "InvalidInput", "ResourceId is required")
		return
	}
	_, _ = io.ReadAll(r.Body)
	writeRESTXML(w, []byte(`<ChangeTagsForResourceResponse xmlns="https://route53.amazonaws.com/doc/2013-04-01/"></ChangeTagsForResourceResponse>`))
}

func (h *Handler) serveRESTCreateHostedZone(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "InvalidInput", "Unable to read request body")
		return
	}
	var req xmlCreateHostedZoneRequest
	if err := xml.Unmarshal(body, &req); err != nil {
		writeRESTError(w, http.StatusBadRequest, "InvalidInput", "invalid request body")
		return
	}
	jsonBody, err := json.Marshal(map[string]any{
		"Name":            req.Name,
		"CallerReference": req.CallerReference,
		"HostedZoneConfig": map[string]any{
			"Comment":     req.HostedZoneConfig.Comment,
			"PrivateZone": req.HostedZoneConfig.PrivateZone,
		},
	})
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "InvalidInput", "invalid request body")
		return
	}
	status, respBody := h.invokeJSON("CreateHostedZone", jsonBody)
	if status != http.StatusOK {
		writeRESTErrorFromJSON(w, status, respBody)
		return
	}
	writeRESTXML(w, jsonCreateHostedZoneToXML(respBody))
}

func (h *Handler) serveRESTListHostedZones(w http.ResponseWriter, r *http.Request) {
	payload := map[string]any{}
	if marker := strings.TrimSpace(r.URL.Query().Get("marker")); marker != "" {
		payload["Marker"] = marker
	}
	if maxItems := strings.TrimSpace(r.URL.Query().Get("maxitems")); maxItems != "" {
		payload["MaxItems"] = maxItems
	}
	jsonBody, _ := json.Marshal(payload)
	status, respBody := h.invokeJSON("ListHostedZones", jsonBody)
	if status != http.StatusOK {
		writeRESTErrorFromJSON(w, status, respBody)
		return
	}
	writeRESTXML(w, jsonListHostedZonesToXML(respBody))
}

func (h *Handler) serveRESTChangeResourceRecordSets(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	suffix := strings.TrimPrefix(path, route53APIPrefix+"/")
	suffix = strings.TrimSuffix(suffix, "/rrset")
	zoneID := strings.TrimPrefix(suffix, "/")
	if zoneID == "" {
		writeRESTError(w, http.StatusBadRequest, "InvalidInput", "HostedZoneId is required")
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "InvalidInput", "Unable to read request body")
		return
	}
	var req xmlChangeResourceRecordSetsRequest
	if err := xml.Unmarshal(body, &req); err != nil {
		writeRESTError(w, http.StatusBadRequest, "InvalidInput", "invalid request body")
		return
	}

	changes := make([]map[string]any, 0, len(req.ChangeBatch.Changes))
	for _, change := range req.ChangeBatch.Changes {
		rrset := map[string]any{
			"Name": change.ResourceRecordSet.Name,
			"Type": change.ResourceRecordSet.Type,
		}
		if change.ResourceRecordSet.AliasTarget != nil {
			rrset["AliasTarget"] = map[string]any{
				"HostedZoneId":         change.ResourceRecordSet.AliasTarget.HostedZoneId,
				"DNSName":              change.ResourceRecordSet.AliasTarget.DNSName,
				"EvaluateTargetHealth": change.ResourceRecordSet.AliasTarget.EvaluateTargetHealth,
			}
		} else {
			records := make([]map[string]string, 0, len(change.ResourceRecordSet.ResourceRecords))
			for _, rr := range change.ResourceRecordSet.ResourceRecords {
				records = append(records, map[string]string{"Value": rr.Value})
			}
			rrset["TTL"] = change.ResourceRecordSet.TTL
			rrset["ResourceRecords"] = records
		}
		changes = append(changes, map[string]any{
			"Action":            change.Action,
			"ResourceRecordSet": rrset,
		})
	}
	jsonBody, err := json.Marshal(map[string]any{
		"HostedZoneId": zoneID,
		"ChangeBatch": map[string]any{
			"Comment": req.ChangeBatch.Comment,
			"Changes": changes,
		},
	})
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "InvalidInput", "invalid request body")
		return
	}

	status, respBody := h.invokeJSON("ChangeResourceRecordSets", jsonBody)
	if status != http.StatusOK {
		writeRESTErrorFromJSON(w, status, respBody)
		return
	}
	writeRESTXML(w, jsonChangeResourceRecordSetsToXML(respBody))
}

func (h *Handler) serveRESTGetHostedZone(w http.ResponseWriter, r *http.Request, zoneID string) {
	jsonBody, _ := json.Marshal(map[string]string{"Id": "/hostedzone/" + zoneID})
	status, respBody := h.invokeJSON("GetHostedZone", jsonBody)
	if status != http.StatusOK {
		writeRESTErrorFromJSON(w, status, respBody)
		return
	}
	writeRESTXML(w, jsonGetHostedZoneToXML(respBody))
}

func (h *Handler) serveRESTDeleteHostedZone(w http.ResponseWriter, r *http.Request, zoneID string) {
	jsonBody, _ := json.Marshal(map[string]string{"Id": "/hostedzone/" + zoneID})
	status, respBody := h.invokeJSON("DeleteHostedZone", jsonBody)
	if status != http.StatusOK {
		writeRESTErrorFromJSON(w, status, respBody)
		return
	}
	writeRESTXML(w, jsonDeleteHostedZoneToXML(respBody))
}

func (h *Handler) serveRESTListResourceRecordSets(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	suffix := strings.TrimPrefix(path, route53APIPrefix+"/")
	suffix = strings.TrimSuffix(suffix, "/rrset")
	zoneID := strings.TrimPrefix(suffix, "/")
	if zoneID == "" {
		writeRESTError(w, http.StatusBadRequest, "InvalidInput", "HostedZoneId is required")
		return
	}

	payload := map[string]string{"HostedZoneId": zoneID}
	if name := strings.TrimSpace(r.URL.Query().Get("name")); name != "" {
		payload["StartRecordName"] = name
	}
	if recordType := strings.TrimSpace(r.URL.Query().Get("type")); recordType != "" {
		payload["StartRecordType"] = recordType
	}
	if maxItems := strings.TrimSpace(r.URL.Query().Get("maxitems")); maxItems != "" {
		payload["MaxItems"] = maxItems
	}
	jsonBody, _ := json.Marshal(payload)
	status, respBody := h.invokeJSON("ListResourceRecordSets", jsonBody)
	if status != http.StatusOK {
		writeRESTErrorFromJSON(w, status, respBody)
		return
	}
	writeRESTXML(w, jsonListResourceRecordSetsToXML(respBody))
}

func (h *Handler) serveRESTGetChange(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	changeID := strings.TrimPrefix(path, route53ChangePrefix+"/")
	if changeID == "" {
		writeRESTError(w, http.StatusBadRequest, "InvalidInput", "ChangeId is required")
		return
	}
	jsonBody, _ := json.Marshal(map[string]string{"Id": "/change/" + changeID})
	status, respBody := h.invokeJSON("GetChange", jsonBody)
	if status != http.StatusOK {
		writeRESTErrorFromJSON(w, status, respBody)
		return
	}
	writeRESTXML(w, jsonGetChangeToXML(respBody))
}

func (h *Handler) invokeJSON(opName string, jsonBody []byte) (int, []byte) {
	rec := httptest.NewRecorder()
	op := contracts.Operation{Name: opName, Protocol: contracts.JSONProtocol11}
	h.ServeOperation(rec, op, jsonBody)
	return rec.Code, rec.Body.Bytes()
}

type xmlCreateHostedZoneRequest struct {
	Name             string `xml:"Name"`
	CallerReference  string `xml:"CallerReference"`
	HostedZoneConfig struct {
		Comment     string `xml:"Comment"`
		PrivateZone bool   `xml:"PrivateZone"`
	} `xml:"HostedZoneConfig"`
}

type xmlChangeResourceRecordSetsRequest struct {
	ChangeBatch struct {
		Comment string `xml:"Comment"`
		Changes []struct {
			Action            string `xml:"Action"`
			ResourceRecordSet struct {
				Name            string `xml:"Name"`
				Type            string `xml:"Type"`
				TTL             int64  `xml:"TTL"`
				ResourceRecords []struct {
					Value string `xml:"Value"`
				} `xml:"ResourceRecords>ResourceRecord"`
				AliasTarget *struct {
					HostedZoneId         string `xml:"HostedZoneId"`
					DNSName              string `xml:"DNSName"`
					EvaluateTargetHealth bool   `xml:"EvaluateTargetHealth"`
				} `xml:"AliasTarget"`
			} `xml:"ResourceRecordSet"`
		} `xml:"Changes>Change"`
	} `xml:"ChangeBatch"`
}

func writeRESTXML(w http.ResponseWriter, payload []byte) {
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(payload)
}

func writeRESTError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `%s<ErrorResponse><Error><Code>%s</Code><Message>%s</Message></Error></ErrorResponse>`,
		xml.Header, xmlEscape(code), xmlEscape(message))
}

func writeRESTErrorFromJSON(w http.ResponseWriter, status int, body []byte) {
	code := "InvalidInput"
	message := "invalid request"
	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err == nil {
		if msg, ok := parsed["message"].(string); ok && msg != "" {
			message = msg
		}
		if typ, ok := parsed["__type"].(string); ok && typ != "" {
			if i := strings.LastIndex(typ, "#"); i >= 0 && i+1 < len(typ) {
				code = typ[i+1:]
			}
		}
	}
	if status == 0 {
		status = http.StatusBadRequest
	}
	writeRESTError(w, status, code, message)
}

func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func jsonCreateHostedZoneToXML(body []byte) []byte {
	var v map[string]any
	if err := json.Unmarshal(body, &v); err != nil {
		return nil
	}
	var b strings.Builder
	b.WriteString(`<CreateHostedZoneResponse xmlns="https://route53.amazonaws.com/doc/2013-04-01/">`)
	writeHostedZoneXML(&b, asMap(v["HostedZone"]))
	writeChangeInfoXML(&b, asMap(v["ChangeInfo"]))
	writeDelegationSetXML(&b, asMap(v["DelegationSet"]))
	if loc, ok := v["Location"].(string); ok && loc != "" {
		b.WriteString(`<Location>`)
		b.WriteString(xmlEscape(loc))
		b.WriteString(`</Location>`)
	}
	b.WriteString(`</CreateHostedZoneResponse>`)
	return []byte(b.String())
}

func jsonListHostedZonesToXML(body []byte) []byte {
	var v map[string]any
	if err := json.Unmarshal(body, &v); err != nil {
		return nil
	}
	var b strings.Builder
	b.WriteString(`<ListHostedZonesResponse xmlns="https://route53.amazonaws.com/doc/2013-04-01/">`)
	b.WriteString(`<HostedZones>`)
	for _, item := range asMapSlice(v["HostedZones"]) {
		writeHostedZoneXML(&b, item)
	}
	b.WriteString(`</HostedZones>`)
	writeBoolElement(&b, "IsTruncated", v["IsTruncated"])
	if maxItems, ok := v["MaxItems"]; ok {
		b.WriteString(`<MaxItems>`)
		b.WriteString(xmlEscape(fmt.Sprint(maxItems)))
		b.WriteString(`</MaxItems>`)
	}
	b.WriteString(`</ListHostedZonesResponse>`)
	return []byte(b.String())
}

func jsonChangeResourceRecordSetsToXML(body []byte) []byte {
	var v map[string]any
	if err := json.Unmarshal(body, &v); err != nil {
		return nil
	}
	var b strings.Builder
	b.WriteString(`<ChangeResourceRecordSetsResponse xmlns="https://route53.amazonaws.com/doc/2013-04-01/">`)
	writeChangeInfoXML(&b, asMap(v["ChangeInfo"]))
	b.WriteString(`</ChangeResourceRecordSetsResponse>`)
	return []byte(b.String())
}

func jsonGetHostedZoneToXML(body []byte) []byte {
	var v map[string]any
	if err := json.Unmarshal(body, &v); err != nil {
		return nil
	}
	var b strings.Builder
	b.WriteString(`<GetHostedZoneResponse xmlns="https://route53.amazonaws.com/doc/2013-04-01/">`)
	writeHostedZoneXML(&b, asMap(v["HostedZone"]))
	writeDelegationSetXML(&b, asMap(v["DelegationSet"]))
	b.WriteString(`</GetHostedZoneResponse>`)
	return []byte(b.String())
}

func jsonDeleteHostedZoneToXML(body []byte) []byte {
	var v map[string]any
	if err := json.Unmarshal(body, &v); err != nil {
		return nil
	}
	var b strings.Builder
	b.WriteString(`<DeleteHostedZoneResponse xmlns="https://route53.amazonaws.com/doc/2013-04-01/">`)
	writeChangeInfoXML(&b, asMap(v["ChangeInfo"]))
	b.WriteString(`</DeleteHostedZoneResponse>`)
	return []byte(b.String())
}

func jsonGetChangeToXML(body []byte) []byte {
	var v map[string]any
	if err := json.Unmarshal(body, &v); err != nil {
		return nil
	}
	var b strings.Builder
	b.WriteString(`<GetChangeResponse xmlns="https://route53.amazonaws.com/doc/2013-04-01/">`)
	writeChangeInfoXML(&b, asMap(v["ChangeInfo"]))
	b.WriteString(`</GetChangeResponse>`)
	return []byte(b.String())
}

func jsonListResourceRecordSetsToXML(body []byte) []byte {
	var v map[string]any
	if err := json.Unmarshal(body, &v); err != nil {
		return nil
	}
	var b strings.Builder
	b.WriteString(`<ListResourceRecordSetsResponse xmlns="https://route53.amazonaws.com/doc/2013-04-01/">`)
	b.WriteString(`<ResourceRecordSets>`)
	for _, item := range asMapSlice(v["ResourceRecordSets"]) {
		writeResourceRecordSetXML(&b, item)
	}
	b.WriteString(`</ResourceRecordSets>`)
	writeBoolElement(&b, "IsTruncated", v["IsTruncated"])
	if maxItems, ok := v["MaxItems"]; ok {
		b.WriteString(`<MaxItems>`)
		b.WriteString(xmlEscape(fmt.Sprint(maxItems)))
		b.WriteString(`</MaxItems>`)
	}
	b.WriteString(`</ListResourceRecordSetsResponse>`)
	return []byte(b.String())
}

func writeResourceRecordSetXML(b *strings.Builder, rrset map[string]any) {
	if rrset == nil {
		return
	}
	b.WriteString(`<ResourceRecordSet>`)
	writeStringElement(b, "Name", rrset["Name"])
	writeStringElement(b, "Type", rrset["Type"])
	if alias := asMap(rrset["AliasTarget"]); alias != nil {
		b.WriteString(`<AliasTarget>`)
		writeStringElement(b, "HostedZoneId", alias["HostedZoneId"])
		writeStringElement(b, "DNSName", alias["DNSName"])
		writeBoolElement(b, "EvaluateTargetHealth", alias["EvaluateTargetHealth"])
		b.WriteString(`</AliasTarget>`)
	} else {
		writeIntElement(b, "TTL", rrset["TTL"])
		if records := asMapSlice(rrset["ResourceRecords"]); len(records) > 0 {
			b.WriteString(`<ResourceRecords>`)
			for _, record := range records {
				b.WriteString(`<ResourceRecord>`)
				writeStringElement(b, "Value", record["Value"])
				b.WriteString(`</ResourceRecord>`)
			}
			b.WriteString(`</ResourceRecords>`)
		}
	}
	b.WriteString(`</ResourceRecordSet>`)
}

func writeHostedZoneXML(b *strings.Builder, zone map[string]any) {
	if zone == nil {
		return
	}
	b.WriteString(`<HostedZone>`)
	writeStringElement(b, "Id", zone["Id"])
	writeStringElement(b, "Name", zone["Name"])
	writeStringElement(b, "CallerReference", zone["CallerReference"])
	writeIntElement(b, "ResourceRecordSetCount", zone["ResourceRecordSetCount"])
	if cfg := asMap(zone["Config"]); cfg != nil {
		b.WriteString(`<Config>`)
		writeStringElement(b, "Comment", cfg["Comment"])
		writeBoolElement(b, "PrivateZone", cfg["PrivateZone"])
		b.WriteString(`</Config>`)
	}
	if created := formatCreatedDate(zone["CreatedDate"]); created != "" {
		writeStringElement(b, "CreatedDate", created)
	}
	b.WriteString(`</HostedZone>`)
}

func writeDelegationSetXML(b *strings.Builder, ds map[string]any) {
	if ds == nil {
		return
	}
	ns := asStringSlice(ds["NameServers"])
	if len(ns) == 0 {
		return
	}
	b.WriteString(`<DelegationSet>`)
	b.WriteString(`<NameServers>`)
	for _, n := range ns {
		writeStringElement(b, "NameServer", n)
	}
	b.WriteString(`</NameServers>`)
	b.WriteString(`</DelegationSet>`)
}

func writeChangeInfoXML(b *strings.Builder, info map[string]any) {
	if info == nil {
		return
	}
	b.WriteString(`<ChangeInfo>`)
	writeStringElement(b, "Id", info["Id"])
	writeStringElement(b, "Status", info["Status"])
	if submitted, ok := info["SubmittedAt"].(string); ok && submitted != "" {
		writeStringElement(b, "SubmittedAt", submitted)
	}
	b.WriteString(`</ChangeInfo>`)
}

func writeStringElement(b *strings.Builder, name string, v any) {
	s, ok := v.(string)
	if !ok || s == "" {
		return
	}
	b.WriteString(`<`)
	b.WriteString(name)
	b.WriteString(`>`)
	b.WriteString(xmlEscape(s))
	b.WriteString(`</`)
	b.WriteString(name)
	b.WriteString(`>`)
}

func writeIntElement(b *strings.Builder, name string, v any) {
	if v == nil {
		return
	}
	var n int64
	switch x := v.(type) {
	case float64:
		n = int64(x)
	case int64:
		n = x
	case int:
		n = int64(x)
	case json.Number:
		parsed, _ := x.Int64()
		n = parsed
	default:
		return
	}
	b.WriteString(`<`)
	b.WriteString(name)
	b.WriteString(`>`)
	b.WriteString(strconv.FormatInt(n, 10))
	b.WriteString(`</`)
	b.WriteString(name)
	b.WriteString(`>`)
}

func writeBoolElement(b *strings.Builder, name string, v any) {
	if v == nil {
		return
	}
	val, ok := v.(bool)
	if !ok {
		return
	}
	b.WriteString(`<`)
	b.WriteString(name)
	b.WriteString(`>`)
	b.WriteString(strconv.FormatBool(val))
	b.WriteString(`</`)
	b.WriteString(name)
	b.WriteString(`>`)
}

func formatCreatedDate(v any) string {
	switch x := v.(type) {
	case float64:
		return time.Unix(int64(x), 0).UTC().Format(time.RFC3339)
	case string:
		return x
	default:
		return ""
	}
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asMapSlice(v any) []map[string]any {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func asStringSlice(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
