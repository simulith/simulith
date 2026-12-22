package route53

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) ServeOperation(w http.ResponseWriter, op contracts.Operation, body []byte) bool {
	switch op.Name {
	case "CreateHostedZone":
		h.createHostedZone(w, op, body)
		return true
	case "ListHostedZones":
		h.listHostedZones(w, op, body)
		return true
	case "ChangeResourceRecordSets":
		h.changeResourceRecordSets(w, op, body)
		return true
	case "GetHostedZone":
		h.getHostedZone(w, op, body)
		return true
	case "ListResourceRecordSets":
		h.listResourceRecordSets(w, op, body)
		return true
	case "DeleteHostedZone":
		h.deleteHostedZone(w, op, body)
		return true
	case "GetChange":
		h.getChange(w, op, body)
		return true
	default:
		writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported operation: "+op.Name))
		return true
	}
}

type createHostedZoneRequest struct {
	Name             string `json:"Name"`
	CallerReference  string `json:"CallerReference"`
	HostedZoneConfig *struct {
		Comment     string `json:"Comment"`
		PrivateZone bool   `json:"PrivateZone"`
	} `json:"HostedZoneConfig"`
}

type listHostedZonesRequest struct {
	MaxItems string `json:"MaxItems"`
	Marker   string `json:"Marker"`
}

type changeResourceRecordSetsRequest struct {
	HostedZoneId string `json:"HostedZoneId"`
	ChangeBatch  struct {
		Comment string `json:"Comment"`
		Changes []struct {
			Action             string `json:"Action"`
			ResourceRecordSet  resourceRecordSetInput `json:"ResourceRecordSet"`
		} `json:"Changes"`
	} `json:"ChangeBatch"`
}

type getHostedZoneRequest struct {
	Id string `json:"Id"`
}

type listResourceRecordSetsRequest struct {
	HostedZoneId      string `json:"HostedZoneId"`
	StartRecordName   string `json:"StartRecordName"`
	StartRecordType   string `json:"StartRecordType"`
	MaxItems          string `json:"MaxItems"`
}

type getChangeRequest struct {
	Id string `json:"Id"`
}

type resourceRecordSetInput struct {
	Name            string `json:"Name"`
	Type            string `json:"Type"`
	TTL             int64  `json:"TTL"`
	ResourceRecords []struct {
		Value string `json:"Value"`
	} `json:"ResourceRecords"`
	AliasTarget *struct {
		HostedZoneId         string `json:"HostedZoneId"`
		DNSName              string `json:"DNSName"`
		EvaluateTargetHealth bool   `json:"EvaluateTargetHealth"`
	} `json:"AliasTarget"`
}

func (h *Handler) createHostedZone(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req createHostedZoneRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := normalizeZoneName(req.Name)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Name is required"))
		return
	}
	callerRef := strings.TrimSpace(req.CallerReference)
	if callerRef == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("CallerReference is required"))
		return
	}

	ctx := context.Background()
	if existing, err := h.Store.GetHostedZoneByCallerReference(ctx, callerRef); err == nil {
		writeJSON(w, op.Protocol, h.createHostedZoneResponse(existing))
		return
	} else if !errors.Is(err, state.ErrRoute53ZoneNotFound) {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to create hosted zone"))
		return
	}

	comment := ""
	privateZone := false
	if req.HostedZoneConfig != nil {
		comment = req.HostedZoneConfig.Comment
		privateZone = req.HostedZoneConfig.PrivateZone
	}

	now := time.Now().UTC().Format(time.RFC3339)
	zone := state.StoredRoute53HostedZone{
		ZoneID:          newZoneID(),
		Name:            name,
		CallerReference: callerRef,
		PrivateZone:     privateZone,
		Comment:         comment,
		CreatedAt:       now,
	}
	if err := h.Store.CreateHostedZone(ctx, zone); err != nil {
		if errors.Is(err, state.ErrRoute53ZoneAlreadyExists) {
			if existing, getErr := h.Store.GetHostedZoneByCallerReference(ctx, callerRef); getErr == nil {
				writeJSON(w, op.Protocol, h.createHostedZoneResponse(existing))
				return
			}
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to create hosted zone"))
		return
	}
	writeJSON(w, op.Protocol, h.createHostedZoneResponse(&zone))
}

func (h *Handler) createHostedZoneResponse(zone *state.StoredRoute53HostedZone) map[string]any {
	created, _ := time.Parse(time.RFC3339, zone.CreatedAt)
	changeID := newChangeID()
	resp := map[string]any{
		"HostedZone": hostedZoneResponse(zone, 2),
		"ChangeInfo": changeInfoResponse(changeID, created),
		"DelegationSet": map[string]any{
			"NameServers": defaultDelegationNameServers,
		},
		"Location": "https://route53.amazonaws.com/2013-04-01/hostedzone/" + zone.ZoneID,
	}
	return resp
}

func (h *Handler) listHostedZones(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req listHostedZonesRequest
	_ = json.Unmarshal(body, &req)

	ctx := context.Background()
	zones, err := h.Store.ListHostedZones(ctx)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list hosted zones"))
		return
	}

	hostedZones := make([]map[string]any, 0, len(zones))
	for i := range zones {
		count, err := h.recordSetCount(ctx, &zones[i])
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to list hosted zones"))
			return
		}
		hostedZones = append(hostedZones, hostedZoneResponse(&zones[i], count))
	}

	writeJSON(w, op.Protocol, map[string]any{
		"HostedZones":  hostedZones,
		"IsTruncated":  false,
		"MaxItems":     maxItemsValue(req.MaxItems),
	})
}

func (h *Handler) changeResourceRecordSets(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req changeResourceRecordSetsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	zoneID := normalizeZoneID(req.HostedZoneId)
	if zoneID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("HostedZoneId is required"))
		return
	}
	if len(req.ChangeBatch.Changes) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("Changes is required"))
		return
	}

	ctx := context.Background()
	zone, err := h.Store.GetHostedZone(ctx, zoneID)
	if err != nil {
		if errors.Is(err, state.ErrRoute53ZoneNotFound) {
			writeServiceError(w, op.Protocol, notFoundException("No hosted zone found with ID: "+zoneID))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to change resource record sets"))
		return
	}

	for _, change := range req.ChangeBatch.Changes {
		action := strings.ToUpper(strings.TrimSpace(change.Action))
		rrset := change.ResourceRecordSet
		recordType := strings.ToUpper(strings.TrimSpace(rrset.Type))
		if recordType != "A" && recordType != "AAAA" && recordType != "CNAME" {
			writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported record type: "+recordType))
			return
		}
		recordName := normalizeRecordName(rrset.Name, zone.Name)
		if recordName == "" {
			writeServiceError(w, op.Protocol, awserrors.Validation("ResourceRecordSet Name is required"))
			return
		}

		switch action {
		case "CREATE", "UPSERT":
			var recordsJSON string
			var ttl int64
			if rrset.AliasTarget != nil {
				if recordType != "A" && recordType != "AAAA" {
					writeServiceError(w, op.Protocol, awserrors.Validation("Alias target is only supported for A/AAAA records"))
					return
				}
				dnsName := strings.TrimSpace(rrset.AliasTarget.DNSName)
				hostedZoneID := strings.TrimSpace(rrset.AliasTarget.HostedZoneId)
				if dnsName == "" || hostedZoneID == "" {
					writeServiceError(w, op.Protocol, awserrors.Validation("AliasTarget HostedZoneId and DNSName are required"))
					return
				}
				encoded, err := encodeRecordData(nil, &state.Route53AliasTarget{
					HostedZoneId:         hostedZoneID,
					DNSName:              dnsName,
					EvaluateTargetHealth: rrset.AliasTarget.EvaluateTargetHealth,
				})
				if err != nil {
					writeServiceError(w, op.Protocol, awserrors.Validation("invalid alias target"))
					return
				}
				recordsJSON = encoded
				ttl = 0
			} else {
				if len(rrset.ResourceRecords) == 0 {
					writeServiceError(w, op.Protocol, awserrors.Validation("ResourceRecords is required"))
					return
				}
				if rrset.TTL <= 0 {
					writeServiceError(w, op.Protocol, awserrors.Validation("TTL is required"))
					return
				}
				values := make([]string, 0, len(rrset.ResourceRecords))
				for _, rr := range rrset.ResourceRecords {
					val := strings.TrimSpace(rr.Value)
					if val == "" {
						writeServiceError(w, op.Protocol, awserrors.Validation("ResourceRecord Value is required"))
						return
					}
					values = append(values, val)
				}
				encoded, err := encodeRecordData(values, nil)
				if err != nil {
					writeServiceError(w, op.Protocol, awserrors.Validation("invalid resource records"))
					return
				}
				recordsJSON = encoded
				ttl = rrset.TTL
			}
			if action == "CREATE" {
				if _, err := h.Store.GetRecordSet(ctx, zone.ZoneID, recordName, recordType); err == nil {
					writeServiceError(w, op.Protocol, invalidChangeBatchException("record already exists"))
					return
				} else if !errors.Is(err, state.ErrRoute53RecordNotFound) {
					writeServiceError(w, op.Protocol, awserrors.Validation("failed to change resource record sets"))
					return
				}
			}
			if err := h.Store.UpsertRecordSet(ctx, state.StoredRoute53RecordSet{
				ZoneID:      zone.ZoneID,
				Name:        recordName,
				Type:        recordType,
				TTL:         ttl,
				RecordsJSON: recordsJSON,
			}); err != nil {
				writeServiceError(w, op.Protocol, awserrors.Validation("failed to change resource record sets"))
				return
			}
		case "DELETE":
			if err := h.Store.DeleteRecordSet(ctx, zone.ZoneID, recordName, recordType); err != nil {
				if errors.Is(err, state.ErrRoute53RecordNotFound) {
					writeServiceError(w, op.Protocol, invalidChangeBatchException("record not found"))
					return
				}
				writeServiceError(w, op.Protocol, awserrors.Validation("failed to change resource record sets"))
				return
			}
		default:
			writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported action: "+action))
			return
		}
	}

	changeID := newChangeID()
	writeJSON(w, op.Protocol, map[string]any{
		"ChangeInfo": changeInfoResponse(changeID, time.Now().UTC()),
	})
}

func (h *Handler) getHostedZone(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req getHostedZoneRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	zoneID := normalizeZoneID(req.Id)
	if zoneID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Id is required"))
		return
	}

	ctx := context.Background()
	zone, err := h.Store.GetHostedZone(ctx, zoneID)
	if err != nil {
		if errors.Is(err, state.ErrRoute53ZoneNotFound) {
			writeServiceError(w, op.Protocol, notFoundException("No hosted zone found with ID: "+zoneID))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to get hosted zone"))
		return
	}
	writeJSON(w, op.Protocol, h.getHostedZoneResponse(zone))
}

func (h *Handler) listResourceRecordSets(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req listResourceRecordSetsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	zoneID := normalizeZoneID(req.HostedZoneId)
	if zoneID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("HostedZoneId is required"))
		return
	}

	ctx := context.Background()
	if _, err := h.Store.GetHostedZone(ctx, zoneID); err != nil {
		if errors.Is(err, state.ErrRoute53ZoneNotFound) {
			writeServiceError(w, op.Protocol, notFoundException("No hosted zone found with ID: "+zoneID))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list resource record sets"))
		return
	}

	records, err := h.Store.ListRecordSets(ctx, zoneID)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list resource record sets"))
		return
	}

	startName := normalizeRecordName(req.StartRecordName, "")
	startType := strings.ToUpper(strings.TrimSpace(req.StartRecordType))
	filtered := make([]state.StoredRoute53RecordSet, 0, len(records))
	for _, record := range records {
		if startName != "" {
			if record.Name < startName {
				continue
			}
			if record.Name == startName && startType != "" && record.Type < startType {
				continue
			}
		}
		filtered = append(filtered, record)
	}

	rrsets := make([]map[string]any, 0, len(filtered))
	for i := range filtered {
		rrset, err := resourceRecordSetResponse(&filtered[i])
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to list resource record sets"))
			return
		}
		rrsets = append(rrsets, rrset)
	}

	writeJSON(w, op.Protocol, map[string]any{
		"ResourceRecordSets": rrsets,
		"IsTruncated":        false,
		"MaxItems":           maxItemsValue(req.MaxItems),
	})
}

func (h *Handler) deleteHostedZone(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req getHostedZoneRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	zoneID := normalizeZoneID(req.Id)
	if zoneID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Id is required"))
		return
	}

	ctx := context.Background()
	if err := h.Store.DeleteHostedZone(ctx, zoneID); err != nil {
		switch {
		case errors.Is(err, state.ErrRoute53ZoneNotFound):
			writeServiceError(w, op.Protocol, notFoundException("No hosted zone found with ID: "+zoneID))
		case errors.Is(err, state.ErrRoute53ZoneNotEmpty):
			writeServiceError(w, op.Protocol, hostedZoneNotEmptyException())
		default:
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete hosted zone"))
		}
		return
	}

	changeID := newChangeID()
	writeJSON(w, op.Protocol, map[string]any{
		"ChangeInfo": changeInfoResponse(changeID, time.Now().UTC()),
	})
}

func (h *Handler) getChange(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req getChangeRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	changeID := normalizeChangeID(req.Id)
	if changeID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Id is required"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"ChangeInfo": changeInfoResponse(changeID, time.Now().UTC()),
	})
}

func (h *Handler) getHostedZoneResponse(zone *state.StoredRoute53HostedZone) map[string]any {
	return map[string]any{
		"HostedZone": hostedZoneResponse(zone, 2),
		"DelegationSet": map[string]any{
			"NameServers": defaultDelegationNameServers,
		},
	}
}

func resourceRecordSetResponse(record *state.StoredRoute53RecordSet) (map[string]any, error) {
	values, alias, err := decodeRecordData(record.RecordsJSON)
	if err != nil {
		return nil, err
	}
	if alias != nil {
		return map[string]any{
			"Name": record.Name,
			"Type": record.Type,
			"AliasTarget": map[string]any{
				"HostedZoneId":         alias.HostedZoneId,
				"DNSName":                alias.DNSName,
				"EvaluateTargetHealth": alias.EvaluateTargetHealth,
			},
		}, nil
	}
	rrs := make([]map[string]string, 0, len(values))
	for _, value := range values {
		rrs = append(rrs, map[string]string{"Value": value})
	}
	return map[string]any{
		"Name":            record.Name,
		"Type":            record.Type,
		"TTL":             record.TTL,
		"ResourceRecords": rrs,
	}, nil
}

func (h *Handler) recordSetCount(ctx context.Context, zone *state.StoredRoute53HostedZone) (int64, error) {
	records, err := h.Store.ListRecordSets(ctx, zone.ZoneID)
	if err != nil {
		return 0, err
	}
	// AWS counts implicit NS + SOA for public zones.
	base := int64(2)
	if zone.PrivateZone {
		base = 0
	}
	return base + int64(len(records)), nil
}

func hostedZoneResponse(zone *state.StoredRoute53HostedZone, recordCount int64) map[string]any {
	created, _ := time.Parse(time.RFC3339, zone.CreatedAt)
	resp := map[string]any{
		"Id":                     "/hostedzone/" + zone.ZoneID,
		"Name":                   zone.Name,
		"CallerReference":        zone.CallerReference,
		"ResourceRecordSetCount": recordCount,
		"Config": map[string]any{
			"Comment":     zone.Comment,
			"PrivateZone": zone.PrivateZone,
		},
	}
	if !created.IsZero() {
		resp["CreatedDate"] = float64(created.Unix())
	}
	return resp
}

func changeInfoResponse(changeID string, submitted time.Time) map[string]any {
	resp := map[string]any{
		"Id":     changeID,
		"Status": "INSYNC",
	}
	if !submitted.IsZero() {
		resp["SubmittedAt"] = submitted.UTC().Format(time.RFC3339)
	}
	return resp
}

func maxItemsValue(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "100"
	}
	return raw
}

func notFoundException(message string) awserrors.Fault {
	return awserrors.ServiceFault("NoSuchHostedZone", message, http.StatusNotFound, nil)
}

func invalidChangeBatchException(message string) awserrors.Fault {
	return awserrors.ServiceFault("InvalidChangeBatch", message, http.StatusBadRequest, nil)
}

func hostedZoneNotEmptyException() awserrors.Fault {
	return awserrors.ServiceFault(
		"HostedZoneNotEmpty",
		"The specified hosted zone contains non-required resource record sets and so cannot be deleted",
		http.StatusBadRequest,
		nil,
	)
}

func writeJSON(w http.ResponseWriter, protocol contracts.JSONProtocol, payload any) {
	w.Header().Set("Content-Type", protocol.MediaType())
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeServiceError(w http.ResponseWriter, protocol contracts.JSONProtocol, fault awserrors.Fault) {
	awserrors.Write(w, protocol, serviceNS, fault)
}
