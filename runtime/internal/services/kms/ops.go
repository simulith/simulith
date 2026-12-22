package kms

import (
	"context"
	"encoding/base64"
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
	case "CreateKey":
		h.createKey(w, op, body)
		return true
	case "DescribeKey":
		h.describeKey(w, op, body)
		return true
	case "GetKeyPolicy":
		h.getKeyPolicy(w, op, body)
		return true
	case "GetKeyRotationStatus":
		h.getKeyRotationStatus(w, op, body)
		return true
	case "EnableKeyRotation":
		h.enableKeyRotation(w, op, body)
		return true
	case "DisableKeyRotation":
		h.disableKeyRotation(w, op, body)
		return true
	case "ListResourceTags":
		h.listResourceTags(w, op, body)
		return true
	case "TagResource":
		h.tagResource(w, op, body)
		return true
	case "UntagResource":
		h.untagResource(w, op, body)
		return true
	case "CreateAlias":
		h.createAlias(w, op, body)
		return true
	case "UpdateAlias":
		h.updateAlias(w, op, body)
		return true
	case "ListAliases":
		h.listAliases(w, op, body)
		return true
	case "Encrypt":
		h.encrypt(w, op, body)
		return true
	case "Decrypt":
		h.decrypt(w, op, body)
		return true
	case "DeleteAlias":
		h.deleteAlias(w, op, body)
		return true
	case "ScheduleKeyDeletion":
		h.scheduleKeyDeletion(w, op, body)
		return true
	default:
		writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported operation: "+op.Name))
		return true
	}
}

type createKeyRequest struct {
	Description           string     `json:"Description"`
	KeyUsage              string     `json:"KeyUsage"`
	KeySpec               string     `json:"KeySpec"`
	CustomerMasterKeySpec string     `json:"CustomerMasterKeySpec"`
	Tags                  []tagEntry `json:"Tags"`
}

type describeKeyRequest struct {
	KeyId string `json:"KeyId"`
}

type getKeyPolicyRequest struct {
	KeyId      string `json:"KeyId"`
	PolicyName string `json:"PolicyName"`
}

type getKeyRotationStatusRequest struct {
	KeyId string `json:"KeyId"`
}

type setKeyRotationRequest struct {
	KeyId string `json:"KeyId"`
}

type listResourceTagsRequest struct {
	KeyId string `json:"KeyId"`
}

type createAliasRequest struct {
	AliasName   string `json:"AliasName"`
	TargetKeyId string `json:"TargetKeyId"`
}

type listAliasesRequest struct {
	KeyId string `json:"KeyId"`
}

type encryptRequest struct {
	KeyId     string `json:"KeyId"`
	Plaintext string `json:"Plaintext"`
}

type decryptRequest struct {
	CiphertextBlob string `json:"CiphertextBlob"`
	KeyId          string `json:"KeyId"`
}

type deleteAliasRequest struct {
	AliasName string `json:"AliasName"`
}

type scheduleKeyDeletionRequest struct {
	KeyId               string `json:"KeyId"`
	PendingWindowInDays int    `json:"PendingWindowInDays"`
}

func (h *Handler) createKey(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req createKeyRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	keySpec := strings.TrimSpace(req.KeySpec)
	if keySpec == "" {
		keySpec = strings.TrimSpace(req.CustomerMasterKeySpec)
	}
	if keySpec == "" {
		keySpec = "SYMMETRIC_DEFAULT"
	}
	keyUsage := strings.TrimSpace(req.KeyUsage)
	if keyUsage == "" {
		keyUsage = "ENCRYPT_DECRYPT"
	}

	keyID := newKeyID()
	now := time.Now().UTC()
	stored := state.StoredKMSKey{
		KeyID:       keyID,
		ARN:         keyARN(h.Region, h.AccountID, keyID),
		Description: strings.TrimSpace(req.Description),
		Enabled:     true,
		KeyUsage:    keyUsage,
		KeySpec:     keySpec,
		TagsJSON:    tagsMapJSON(tagsMapFromEntries(req.Tags)),
		CreatedAt:   now.Format(time.RFC3339),
	}
	if err := h.Store.CreateKey(context.Background(), stored); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store key"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"KeyMetadata": keyMetadataResponse(h.AccountID, stored),
	})
}

func (h *Handler) describeKey(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req describeKeyRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	keyID := strings.TrimSpace(req.KeyId)
	if keyID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("KeyId is required"))
		return
	}
	key, err := h.Store.GetKey(context.Background(), keyID)
	if err != nil {
		if errors.Is(err, state.ErrKMSKeyNotFound) || errors.Is(err, state.ErrKMSAliasNotFound) {
			writeServiceError(w, op.Protocol, notFoundException("Key '"+keyID+"' does not exist"))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load key"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"KeyMetadata": keyMetadataResponse(h.AccountID, *key),
	})
}

func (h *Handler) getKeyPolicy(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req getKeyPolicyRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	keyID := strings.TrimSpace(req.KeyId)
	if keyID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("KeyId is required"))
		return
	}
	policyName := strings.TrimSpace(req.PolicyName)
	if policyName == "" {
		policyName = "default"
	}
	key, err := h.Store.GetKey(context.Background(), keyID)
	if err != nil {
		if errors.Is(err, state.ErrKMSKeyNotFound) || errors.Is(err, state.ErrKMSAliasNotFound) {
			writeServiceError(w, op.Protocol, notFoundException("Key '"+keyID+"' does not exist"))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load key"))
		return
	}
	policy := defaultKeyPolicy(h.AccountID)
	writeJSON(w, op.Protocol, map[string]any{
		"KeyId":      key.KeyID,
		"PolicyName": policyName,
		"Policy":     policy,
	})
}

func defaultKeyPolicy(accountID string) string {
	doc := map[string]any{
		"Version": "2012-10-17",
		"Id":      "key-default-1",
		"Statement": []map[string]any{
			{
				"Sid":    "Enable IAM User Permissions",
				"Effect": "Allow",
				"Principal": map[string]string{
					"AWS": "arn:aws:iam::" + accountID + ":root",
				},
				"Action":   "kms:*",
				"Resource": "*",
			},
		},
	}
	b, _ := json.Marshal(doc)
	return string(b)
}

func (h *Handler) getKeyRotationStatus(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req getKeyRotationStatusRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	keyID := strings.TrimSpace(req.KeyId)
	if keyID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("KeyId is required"))
		return
	}
	key, err := h.Store.GetKey(context.Background(), keyID)
	if err != nil {
		if errors.Is(err, state.ErrKMSKeyNotFound) || errors.Is(err, state.ErrKMSAliasNotFound) {
			writeServiceError(w, op.Protocol, notFoundException("Key '"+keyID+"' does not exist"))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load key"))
		return
	}
	out := map[string]any{
		"KeyId":              key.KeyID,
		"KeyRotationEnabled": key.RotationEnabled,
	}
	if key.RotationEnabled {
		// AWS returns the default automatic period when rotation is on.
		out["RotationPeriodInDays"] = 365
	}
	writeJSON(w, op.Protocol, out)
}

func (h *Handler) enableKeyRotation(w http.ResponseWriter, op contracts.Operation, body []byte) {
	h.setKeyRotation(w, op, body, true)
}

func (h *Handler) disableKeyRotation(w http.ResponseWriter, op contracts.Operation, body []byte) {
	h.setKeyRotation(w, op, body, false)
}

func (h *Handler) setKeyRotation(w http.ResponseWriter, op contracts.Operation, body []byte, enabled bool) {
	var req setKeyRotationRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	keyID := strings.TrimSpace(req.KeyId)
	if keyID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("KeyId is required"))
		return
	}
	if err := h.Store.SetKeyRotation(context.Background(), keyID, enabled); err != nil {
		if errors.Is(err, state.ErrKMSKeyNotFound) || errors.Is(err, state.ErrKMSAliasNotFound) {
			writeServiceError(w, op.Protocol, notFoundException("Key '"+keyID+"' does not exist"))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update key rotation"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) listResourceTags(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req listResourceTagsRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	keyID := strings.TrimSpace(req.KeyId)
	if keyID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("KeyId is required"))
		return
	}
	key, err := h.Store.GetKey(context.Background(), keyID)
	if err != nil {
		if errors.Is(err, state.ErrKMSKeyNotFound) || errors.Is(err, state.ErrKMSAliasNotFound) {
			writeServiceError(w, op.Protocol, notFoundException("Key '"+keyID+"' does not exist"))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load key"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"Tags":      tagsEntriesFromMap(parseTagsMapJSON(key.TagsJSON)),
		"Truncated": false,
	})
}

func (h *Handler) createAlias(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req createAliasRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	aliasName := normalizeAliasName(req.AliasName)
	if aliasName == "" || aliasName == "alias/" {
		writeServiceError(w, op.Protocol, awserrors.Validation("AliasName is required"))
		return
	}
	targetKeyID := strings.TrimSpace(req.TargetKeyId)
	if targetKeyID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("TargetKeyId is required"))
		return
	}
	ctx := context.Background()
	key, err := h.Store.GetKey(ctx, targetKeyID)
	if err != nil {
		if errors.Is(err, state.ErrKMSKeyNotFound) {
			writeServiceError(w, op.Protocol, notFoundException("Key '"+targetKeyID+"' does not exist"))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load target key"))
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	alias := state.StoredKMSAlias{
		AliasName:   aliasName,
		TargetKeyID: key.KeyID,
		ARN:         aliasARN(h.Region, h.AccountID, aliasName),
		CreatedAt:   now,
	}
	if err := h.Store.CreateAlias(ctx, alias); err != nil {
		if errors.Is(err, state.ErrKMSAliasAlreadyExists) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"AlreadyExistsException",
				"An alias with the name "+aliasName+" already exists",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to create alias"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) updateAlias(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req createAliasRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	aliasName := normalizeAliasName(req.AliasName)
	if aliasName == "" || aliasName == "alias/" {
		writeServiceError(w, op.Protocol, awserrors.Validation("AliasName is required"))
		return
	}
	targetKeyID := strings.TrimSpace(req.TargetKeyId)
	if targetKeyID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("TargetKeyId is required"))
		return
	}
	ctx := context.Background()
	key, err := h.Store.GetKey(ctx, targetKeyID)
	if err != nil {
		if errors.Is(err, state.ErrKMSKeyNotFound) {
			writeServiceError(w, op.Protocol, notFoundException("Key '"+targetKeyID+"' does not exist"))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load target key"))
		return
	}
	if err := h.Store.UpdateAlias(ctx, aliasName, key.KeyID); err != nil {
		if errors.Is(err, state.ErrKMSAliasNotFound) {
			writeServiceError(w, op.Protocol, notFoundException("Alias '"+aliasName+"' does not exist"))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update alias"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) listAliases(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req listAliasesRequest
	_ = json.Unmarshal(body, &req)
	aliases, err := h.Store.ListAliases(context.Background(), strings.TrimSpace(req.KeyId))
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list aliases"))
		return
	}
	items := make([]map[string]any, 0, len(aliases))
	for _, a := range aliases {
		items = append(items, aliasListEntry(a))
	}
	writeJSON(w, op.Protocol, map[string]any{
		"Aliases":   items,
		"Truncated": false,
	})
}

func (h *Handler) encrypt(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req encryptRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	keyID := strings.TrimSpace(req.KeyId)
	if keyID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("KeyId is required"))
		return
	}
	if strings.TrimSpace(req.Plaintext) == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Plaintext is required"))
		return
	}
	plain, err := base64.StdEncoding.DecodeString(req.Plaintext)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("Plaintext must be base64"))
		return
	}
	key, err := h.Store.GetKey(context.Background(), keyID)
	if err != nil {
		if errors.Is(err, state.ErrKMSKeyNotFound) || errors.Is(err, state.ErrKMSAliasNotFound) {
			writeServiceError(w, op.Protocol, notFoundException("Key '"+keyID+"' does not exist"))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load key"))
		return
	}
	if !key.Enabled {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"DisabledException",
			"Key '"+key.KeyID+"' is disabled",
			http.StatusBadRequest,
			nil,
		))
		return
	}
	blob := EncryptPlaintext(key.KeyID, plain)
	writeJSON(w, op.Protocol, map[string]any{
		"CiphertextBlob":      base64.StdEncoding.EncodeToString(blob),
		"KeyId":               key.KeyID,
		"EncryptionAlgorithm": "SYMMETRIC_DEFAULT",
	})
}

func (h *Handler) decrypt(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req decryptRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	if strings.TrimSpace(req.CiphertextBlob) == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("CiphertextBlob is required"))
		return
	}
	blob, err := base64.StdEncoding.DecodeString(req.CiphertextBlob)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("CiphertextBlob must be base64"))
		return
	}
	keyID, plain, err := DecryptCiphertext(blob)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"InvalidCiphertextException",
			"Invalid ciphertext",
			http.StatusBadRequest,
			nil,
		))
		return
	}
	if reqKey := strings.TrimSpace(req.KeyId); reqKey != "" {
		key, err := h.Store.GetKey(context.Background(), reqKey)
		if err != nil {
			writeServiceError(w, op.Protocol, notFoundException("Key '"+reqKey+"' does not exist"))
			return
		}
		if key.KeyID != keyID {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"IncorrectKeyException",
				"Key mismatch",
				http.StatusBadRequest,
				nil,
			))
			return
		}
	} else {
		if _, err := h.Store.GetKey(context.Background(), keyID); err != nil {
			if errors.Is(err, state.ErrKMSKeyNotFound) {
				writeServiceError(w, op.Protocol, notFoundException("Key '"+keyID+"' does not exist"))
				return
			}
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to load key"))
			return
		}
	}
	writeJSON(w, op.Protocol, map[string]any{
		"KeyId":               keyID,
		"Plaintext":           base64.StdEncoding.EncodeToString(plain),
		"EncryptionAlgorithm": "SYMMETRIC_DEFAULT",
	})
}

func (h *Handler) deleteAlias(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req deleteAliasRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	aliasName := normalizeAliasName(req.AliasName)
	if aliasName == "" || aliasName == "alias/" {
		writeServiceError(w, op.Protocol, awserrors.Validation("AliasName is required"))
		return
	}
	if err := h.Store.DeleteAlias(context.Background(), aliasName); err != nil {
		if errors.Is(err, state.ErrKMSAliasNotFound) {
			writeServiceError(w, op.Protocol, notFoundException("Alias '"+aliasName+"' does not exist"))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete alias"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) scheduleKeyDeletion(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req scheduleKeyDeletionRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	keyID := strings.TrimSpace(req.KeyId)
	if keyID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("KeyId is required"))
		return
	}
	window := req.PendingWindowInDays
	if window == 0 {
		window = 30
	}
	if window < 7 || window > 30 {
		writeServiceError(w, op.Protocol, awserrors.Validation("PendingWindowInDays must be between 7 and 30, inclusive"))
		return
	}
	ctx := context.Background()
	key, err := h.Store.GetKey(ctx, keyID)
	if err != nil {
		if errors.Is(err, state.ErrKMSKeyNotFound) || errors.Is(err, state.ErrKMSAliasNotFound) {
			writeServiceError(w, op.Protocol, notFoundException("Key '"+keyID+"' does not exist"))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load key"))
		return
	}
	if err := h.Store.DeleteKey(ctx, key.KeyID); err != nil {
		if errors.Is(err, state.ErrKMSKeyHasAliases) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"KMSInvalidStateException",
				"Unable to schedule key deletion while key arn:aws:kms:"+h.Region+":"+h.AccountID+":key/"+key.KeyID+" has aliases.",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		if errors.Is(err, state.ErrKMSKeyNotFound) {
			writeServiceError(w, op.Protocol, notFoundException("Key '"+keyID+"' does not exist"))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to schedule key deletion"))
		return
	}
	deletionDate := time.Now().UTC().AddDate(0, 0, window)
	writeJSON(w, op.Protocol, map[string]any{
		"KeyId":        key.KeyID,
		"DeletionDate": float64(deletionDate.Unix()),
	})
}

func keyMetadataResponse(accountID string, key state.StoredKMSKey) map[string]any {
	created, _ := time.Parse(time.RFC3339, key.CreatedAt)
	keyState := "Enabled"
	if !key.Enabled {
		keyState = "Disabled"
	}
	meta := map[string]any{
		"AWSAccountId":          accountID,
		"KeyId":                 key.KeyID,
		"Arn":                   key.ARN,
		"Enabled":               key.Enabled,
		"Description":           key.Description,
		"KeyUsage":              key.KeyUsage,
		"KeyState":              keyState,
		"Origin":                "AWS_KMS",
		"KeyManager":            "CUSTOMER",
		"CustomerMasterKeySpec": key.KeySpec,
		"KeySpec":               key.KeySpec,
		"EncryptionAlgorithms":  []string{"SYMMETRIC_DEFAULT"},
		"MultiRegion":           false,
	}
	if !created.IsZero() {
		meta["CreationDate"] = float64(created.Unix())
	}
	return meta
}

func aliasListEntry(a state.StoredKMSAlias) map[string]any {
	entry := map[string]any{
		"AliasName":   a.AliasName,
		"AliasArn":    a.ARN,
		"TargetKeyId": a.TargetKeyID,
	}
	created, _ := time.Parse(time.RFC3339, a.CreatedAt)
	if !created.IsZero() {
		entry["CreationDate"] = float64(created.Unix())
	}
	return entry
}

func notFoundException(message string) awserrors.Fault {
	return awserrors.ServiceFault("NotFoundException", message, http.StatusBadRequest, nil)
}

func writeJSON(w http.ResponseWriter, protocol contracts.JSONProtocol, payload any) {
	w.Header().Set("Content-Type", protocol.MediaType())
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeServiceError(w http.ResponseWriter, protocol contracts.JSONProtocol, fault awserrors.Fault) {
	awserrors.Write(w, protocol, serviceNS, fault)
}
