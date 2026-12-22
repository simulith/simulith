package acm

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

const (
	statusPendingValidation = "PENDING_VALIDATION"
	statusIssued            = "ISSUED"
	statusValidationSuccess = "SUCCESS"
)

func (h *Handler) ServeOperation(w http.ResponseWriter, op contracts.Operation, body []byte) bool {
	switch op.Name {
	case "RequestCertificate":
		h.requestCertificate(w, op, body)
		return true
	case "DescribeCertificate":
		h.describeCertificate(w, op, body)
		return true
	case "ListCertificates":
		h.listCertificates(w, op, body)
		return true
	case "DeleteCertificate":
		h.deleteCertificate(w, op, body)
		return true
	case "ListTagsForCertificate":
		h.listTagsForCertificate(w, op, body)
		return true
	default:
		writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported operation: "+op.Name))
		return true
	}
}

type requestCertificateRequest struct {
	DomainName              string   `json:"DomainName"`
	SubjectAlternativeNames []string `json:"SubjectAlternativeNames"`
	ValidationMethod        string   `json:"ValidationMethod"`
	ClientToken             string   `json:"ClientToken"`
	IdempotencyToken        string   `json:"IdempotencyToken"`
}

type describeCertificateRequest struct {
	CertificateArn string `json:"CertificateArn"`
}

type listCertificatesRequest struct {
	CertificateStatuses []string `json:"CertificateStatuses"`
}

type deleteCertificateRequest struct {
	CertificateArn string `json:"CertificateArn"`
}

func (h *Handler) requestCertificate(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req requestCertificateRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	domainName := normalizeDomainName(req.DomainName)
	if domainName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DomainName is required"))
		return
	}

	ctx := context.Background()
	clientToken := strings.TrimSpace(req.ClientToken)
	if clientToken == "" {
		clientToken = strings.TrimSpace(req.IdempotencyToken)
	}
	if clientToken != "" {
		if existing, err := h.Store.GetCertificateByClientToken(ctx, clientToken); err == nil {
			writeJSON(w, op.Protocol, map[string]any{
				"CertificateArn": existing.CertificateARN,
			})
			return
		} else if !errors.Is(err, state.ErrACMCertificateNotFound) {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to request certificate"))
			return
		}
	}

	validationMethod := strings.ToUpper(strings.TrimSpace(req.ValidationMethod))
	if validationMethod == "" {
		validationMethod = "DNS"
	}
	if validationMethod != "DNS" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported validation method: "+validationMethod))
		return
	}

	sans := normalizeSubjectAlternativeNames(req.SubjectAlternativeNames, domainName)
	sansJSON, err := json.Marshal(sans)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid subject alternative names"))
		return
	}

	options := buildDomainValidationOptions(domainName, sans)
	optionsJSON, err := json.Marshal(options)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid validation options"))
		return
	}

	certID := newCertificateID()
	arn := certificateARN(h.Region, h.AccountID, certID)
	now := time.Now().UTC().Format(time.RFC3339)
	cert := state.StoredACMCertificate{
		CertificateARN:            arn,
		CertificateID:             certID,
		DomainName:                domainName,
		SubjectAlternativeNamesJSON: string(sansJSON),
		ValidationMethod:          validationMethod,
		Status:                    statusPendingValidation,
		ClientToken:               clientToken,
		ValidationOptionsJSON:     string(optionsJSON),
		CreatedAt:                 now,
	}
	if err := h.Store.CreateCertificate(ctx, cert); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to request certificate"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"CertificateArn": arn,
	})
}

func (h *Handler) describeCertificate(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req describeCertificateRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	arn := strings.TrimSpace(req.CertificateArn)
	if arn == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("CertificateArn is required"))
		return
	}

	ctx := context.Background()
	cert, err := h.Store.GetCertificate(ctx, arn)
	if err != nil {
		if errors.Is(err, state.ErrACMCertificateNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFoundException("Certificate "+arn+" was not found"))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to describe certificate"))
		return
	}

	cert, err = h.ensureIssued(ctx, cert)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to describe certificate"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"Certificate": certificateResponse(cert),
	})
}

func (h *Handler) listCertificates(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req listCertificatesRequest
	_ = json.Unmarshal(body, &req)

	ctx := context.Background()
	certs, err := h.Store.ListCertificates(ctx)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list certificates"))
		return
	}

	statusFilter := make(map[string]struct{}, len(req.CertificateStatuses))
	for _, status := range req.CertificateStatuses {
		status = strings.ToUpper(strings.TrimSpace(status))
		if status != "" {
			statusFilter[status] = struct{}{}
		}
	}

	summaries := make([]map[string]any, 0, len(certs))
	for i := range certs {
		cert := &certs[i]
		if cert.Status == statusPendingValidation {
			updated, err := h.ensureIssued(ctx, cert)
			if err != nil {
				writeServiceError(w, op.Protocol, awserrors.Validation("failed to list certificates"))
				return
			}
			cert = updated
		}
		if len(statusFilter) > 0 {
			if _, ok := statusFilter[strings.ToUpper(cert.Status)]; !ok {
				continue
			}
		}
		summaries = append(summaries, certificateSummary(cert))
	}

	writeJSON(w, op.Protocol, map[string]any{
		"CertificateSummaryList": summaries,
	})
}

func (h *Handler) deleteCertificate(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req deleteCertificateRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	arn := strings.TrimSpace(req.CertificateArn)
	if arn == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("CertificateArn is required"))
		return
	}

	ctx := context.Background()
	if err := h.Store.DeleteCertificate(ctx, arn); err != nil {
		if errors.Is(err, state.ErrACMCertificateNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFoundException("Certificate "+arn+" was not found"))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete certificate"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) listTagsForCertificate(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req describeCertificateRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	arn := strings.TrimSpace(req.CertificateArn)
	if arn == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("CertificateArn is required"))
		return
	}

	ctx := context.Background()
	if _, err := h.Store.GetCertificate(ctx, arn); err != nil {
		if errors.Is(err, state.ErrACMCertificateNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFoundException("Certificate "+arn+" was not found"))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list tags for certificate"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"Tags": []any{},
	})
}

// ensureIssued applies the local DNS validation stub: first describe/list flips PENDING_VALIDATION → ISSUED.
func (h *Handler) ensureIssued(ctx context.Context, cert *state.StoredACMCertificate) (*state.StoredACMCertificate, error) {
	if cert.Status != statusPendingValidation {
		return cert, nil
	}
	issuedAt := time.Now().UTC().Format(time.RFC3339)
	if err := h.Store.UpdateCertificateStatus(ctx, cert.CertificateARN, statusIssued, issuedAt); err != nil {
		return nil, err
	}
	cert.Status = statusIssued
	cert.IssuedAt = issuedAt
	return cert, nil
}

func normalizeSubjectAlternativeNames(sans []string, primary string) []string {
	seen := map[string]struct{}{primary: {}}
	out := make([]string, 0, len(sans)+1)
	for _, name := range sans {
		name = normalizeDomainName(name)
		if name == "" || name == primary {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

func buildDomainValidationOptions(primary string, sans []string) []map[string]any {
	domains := append([]string{primary}, sans...)
	options := make([]map[string]any, 0, len(domains))
	for _, domain := range domains {
		options = append(options, map[string]any{
			"DomainName":       domain,
			"ValidationDomain": domain,
			"ValidationMethod": "DNS",
			"ValidationStatus": statusPendingValidation,
			"ResourceRecord": map[string]any{
				"Name":  validationRecordName(domain),
				"Type":  "CNAME",
				"Value": validationRecordValue(domain),
			},
		})
	}
	return options
}

func certificateResponse(cert *state.StoredACMCertificate) map[string]any {
	var sans []string
	_ = json.Unmarshal([]byte(cert.SubjectAlternativeNamesJSON), &sans)
	var options []map[string]any
	_ = json.Unmarshal([]byte(cert.ValidationOptionsJSON), &options)

	resp := map[string]any{
		"CertificateArn":        cert.CertificateARN,
		"DomainName":            cert.DomainName,
		"Status":                cert.Status,
		"Type":                  "AMAZON_ISSUED",
		"CertificateKeyPairOrigin": "AWS_MANAGED",
		"ValidationMethod":      cert.ValidationMethod,
	}
	if len(sans) > 0 {
		resp["SubjectAlternativeNames"] = sans
	}
	if len(options) > 0 {
		if cert.Status == statusIssued {
			for i := range options {
				options[i]["ValidationStatus"] = statusValidationSuccess
			}
		}
		resp["DomainValidationOptions"] = options
	}
	created, _ := time.Parse(time.RFC3339, cert.CreatedAt)
	if !created.IsZero() {
		resp["CreatedAt"] = created.UTC().Unix()
	}
	if cert.IssuedAt != "" {
		issued, _ := time.Parse(time.RFC3339, cert.IssuedAt)
		if !issued.IsZero() {
			resp["IssuedAt"] = issued.UTC().Unix()
		}
	}
	return resp
}

func certificateSummary(cert *state.StoredACMCertificate) map[string]any {
	return map[string]any{
		"CertificateArn": cert.CertificateARN,
		"DomainName":     cert.DomainName,
		"Status":         cert.Status,
	}
}

func resourceNotFoundException(message string) awserrors.Fault {
	return awserrors.ServiceFault("ResourceNotFoundException", message, http.StatusBadRequest, nil)
}

func writeJSON(w http.ResponseWriter, protocol contracts.JSONProtocol, payload any) {
	w.Header().Set("Content-Type", protocol.MediaType())
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeServiceError(w http.ResponseWriter, protocol contracts.JSONProtocol, fault awserrors.Fault) {
	awserrors.Write(w, protocol, serviceNS, fault)
}
