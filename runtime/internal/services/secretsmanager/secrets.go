package secretsmanager

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

func (h *Handler) ServeOperation(w http.ResponseWriter, op contracts.Operation, body []byte) bool {
	switch op.Name {
	case "CreateSecret":
		h.createSecret(w, op, body)
		return true
	case "DescribeSecret":
		h.describeSecret(w, op, body)
		return true
	case "PutSecretValue":
		h.putSecretValue(w, op, body)
		return true
	case "GetResourcePolicy":
		h.getResourcePolicy(w, op, body)
		return true
	case "GetSecretValue":
		h.getSecretValue(w, op, body)
		return true
	case "ListSecrets":
		h.listSecrets(w, op, body)
		return true
	case "DeleteSecret":
		h.deleteSecret(w, op, body)
		return true
	case "TagResource":
		h.tagResource(w, op, body)
		return true
	case "UntagResource":
		h.untagResource(w, op, body)
		return true
	default:
		writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported operation: "+op.Name))
		return true
	}
}

type createSecretRequest struct {
	Name         string            `json:"Name"`
	SecretString string            `json:"SecretString"`
	Description  string            `json:"Description"`
	KmsKeyId     string            `json:"KmsKeyId"`
	Tags         []tagEntry `json:"Tags"`
}

type getSecretValueRequest struct {
	SecretId  string `json:"SecretId"`
	VersionId string `json:"VersionId"`
}

type describeSecretRequest struct {
	SecretId string `json:"SecretId"`
}

type putSecretValueRequest struct {
	SecretId      string   `json:"SecretId"`
	SecretString  string   `json:"SecretString"`
	VersionStages []string `json:"VersionStages"`
}

type getResourcePolicyRequest struct {
	SecretId string `json:"SecretId"`
}

type deleteSecretRequest struct {
	SecretId                   string `json:"SecretId"`
	ForceDeleteWithoutRecovery *bool  `json:"ForceDeleteWithoutRecovery"`
}

func (h *Handler) createSecret(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req createSecretRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Name is required"))
		return
	}
	secretString := strings.TrimSpace(req.SecretString)
	kmsKeyID := strings.TrimSpace(req.KmsKeyId)

	ctx := context.Background()
	if kmsKeyID != "" && h.KMS != nil {
		key, err := h.KMS.GetKey(ctx, kmsKeyID)
		if err != nil {
			if errors.Is(err, state.ErrKMSKeyNotFound) || errors.Is(err, state.ErrKMSAliasNotFound) {
				writeServiceError(w, op.Protocol, awserrors.ServiceFault(
					"InvalidParameterException",
					"Invalid KMS key id",
					http.StatusBadRequest,
					nil,
				))
				return
			}
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to validate kms key"))
			return
		}
		kmsKeyID = key.ARN
	}

	if _, err := h.Store.GetSecretByName(ctx, name); err == nil {
		writeServiceError(w, op.Protocol, awserrors.ServiceFault(
			"ResourceExistsException",
			fmt.Sprintf("The operation failed because the secret %s already exists.", name),
			http.StatusBadRequest,
			nil,
		))
		return
	} else if !errors.Is(err, state.ErrSecretNotFound) {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load secret"))
		return
	}

	suffix, err := randomSuffix(6)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to generate secret id"))
		return
	}
	now := time.Now().UTC()
	arn := secretARN(h.Region, h.AccountID, name, suffix)
	stored := state.StoredSecret{
		ARN:          arn,
		Name:         name,
		SecretString: secretString,
		Description:  strings.TrimSpace(req.Description),
		KmsKeyId:     kmsKeyID,
		TagsJSON:     tagsMapJSON(tagsMapFromEntries(req.Tags)),
		CreatedAt:    now.Format(time.RFC3339),
	}
	if secretString != "" {
		versionID, err := randomHex(16)
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to generate version id"))
			return
		}
		stored.VersionID = versionID
	}
	if err := h.Store.CreateSecret(ctx, stored); err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceExistsException",
				fmt.Sprintf("The operation failed because the secret %s already exists.", name),
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store secret"))
		return
	}

	resp := map[string]any{
		"ARN":  arn,
		"Name": name,
	}
	if stored.VersionID != "" {
		resp["VersionId"] = stored.VersionID
	}
	writeJSON(w, op.Protocol, resp)
}

func (h *Handler) describeSecret(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req describeSecretRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	secretID := strings.TrimSpace(req.SecretId)
	if secretID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("SecretId is required"))
		return
	}

	sec, err := h.loadSecret(context.Background(), secretID)
	if err != nil {
		if errors.Is(err, state.ErrSecretNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound(secretID))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load secret"))
		return
	}

	created, _ := time.Parse(time.RFC3339, sec.CreatedAt)
	resp := map[string]any{
		"ARN":  sec.ARN,
		"Name": sec.Name,
	}
	if sec.Description != "" {
		resp["Description"] = sec.Description
	}
	if sec.KmsKeyId != "" {
		resp["KmsKeyId"] = sec.KmsKeyId
	}
	if !created.IsZero() {
		unix := created.Unix()
		resp["CreatedDate"] = unix
		resp["LastChangedDate"] = unix
	}
	if sec.VersionID != "" && sec.SecretString != "" {
		resp["VersionIdsToStages"] = map[string]any{
			sec.VersionID: []string{"AWSCURRENT"},
		}
	} else {
		resp["VersionIdsToStages"] = map[string]any{}
	}
	if tags := secretTagsResponse(sec.TagsJSON); len(tags) > 0 {
		resp["Tags"] = tags
	}
	writeJSON(w, op.Protocol, resp)
}

func (h *Handler) getResourcePolicy(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req getResourcePolicyRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	secretID := strings.TrimSpace(req.SecretId)
	if secretID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("SecretId is required"))
		return
	}

	sec, err := h.loadSecret(context.Background(), secretID)
	if err != nil {
		if errors.Is(err, state.ErrSecretNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound(secretID))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load secret"))
		return
	}

	// Terraform reads policy after create; empty string breaks JSON parsing.
	// Return a valid no-op IAM policy document when none is attached locally.
	writeJSON(w, op.Protocol, map[string]any{
		"ARN":            sec.ARN,
		"Name":           sec.Name,
		"ResourcePolicy": `{"Version":"2012-10-17","Statement":[]}`,
	})
}

func (h *Handler) putSecretValue(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req putSecretValueRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	secretID := strings.TrimSpace(req.SecretId)
	if secretID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("SecretId is required"))
		return
	}
	if strings.TrimSpace(req.SecretString) == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("SecretString is required"))
		return
	}

	ctx := context.Background()
	sec, err := h.loadSecret(ctx, secretID)
	if err != nil {
		if errors.Is(err, state.ErrSecretNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound(secretID))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load secret"))
		return
	}

	versionID, err := randomHex(16)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to generate version id"))
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if err := h.Store.UpdateSecretValue(ctx, sec.Name, req.SecretString, versionID, now); err != nil {
		if errors.Is(err, state.ErrSecretNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound(secretID))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update secret"))
		return
	}

	stages := req.VersionStages
	if len(stages) == 0 {
		stages = []string{"AWSCURRENT"}
	}
	writeJSON(w, op.Protocol, map[string]any{
		"ARN":           sec.ARN,
		"Name":          sec.Name,
		"VersionId":     versionID,
		"VersionStages": stages,
	})
}

func (h *Handler) getSecretValue(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req getSecretValueRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	secretID := strings.TrimSpace(req.SecretId)
	if secretID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("SecretId is required"))
		return
	}

	sec, err := h.loadSecret(context.Background(), secretID)
	if err != nil {
		if errors.Is(err, state.ErrSecretNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound(secretID))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load secret"))
		return
	}
	if reqVersion := strings.TrimSpace(req.VersionId); reqVersion != "" && reqVersion != sec.VersionID {
		writeServiceError(w, op.Protocol, resourceNotFound(secretID))
		return
	}
	if sec.VersionID == "" || sec.SecretString == "" {
		writeServiceError(w, op.Protocol, resourceNotFound(secretID))
		return
	}

	created, _ := time.Parse(time.RFC3339, sec.CreatedAt)
	writeJSON(w, op.Protocol, map[string]any{
		"ARN":           sec.ARN,
		"Name":          sec.Name,
		"SecretString":  sec.SecretString,
		"VersionId":     sec.VersionID,
		"VersionStages": []string{"AWSCURRENT"},
		"CreatedDate":   created.Unix(),
	})
}

func (h *Handler) listSecrets(w http.ResponseWriter, op contracts.Operation, _ []byte) {
	secrets, err := h.Store.ListSecrets(context.Background())
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list secrets"))
		return
	}

	list := make([]map[string]any, 0, len(secrets))
	for _, sec := range secrets {
		changed, _ := time.Parse(time.RFC3339, sec.CreatedAt)
		entry := map[string]any{
			"ARN":  sec.ARN,
			"Name": sec.Name,
		}
		if sec.Description != "" {
			entry["Description"] = sec.Description
		}
		if !changed.IsZero() {
			entry["LastChangedDate"] = changed.Unix()
		}
		if tags := secretTagsResponse(sec.TagsJSON); len(tags) > 0 {
			entry["Tags"] = tags
		}
		list = append(list, entry)
	}

	writeJSON(w, op.Protocol, map[string]any{
		"SecretList": list,
	})
}

func (h *Handler) deleteSecret(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req deleteSecretRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	secretID := strings.TrimSpace(req.SecretId)
	if secretID == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("SecretId is required"))
		return
	}

	ctx := context.Background()
	sec, err := h.loadSecret(ctx, secretID)
	if err != nil {
		if errors.Is(err, state.ErrSecretNotFound) {
			writeServiceError(w, op.Protocol, resourceNotFound(secretID))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load secret"))
		return
	}

	ok, err := h.Store.DeleteSecret(ctx, sec.Name)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete secret"))
		return
	}
	if !ok {
		writeServiceError(w, op.Protocol, resourceNotFound(secretID))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"ARN":           sec.ARN,
		"Name":          sec.Name,
		"DeletionDate":  time.Now().UTC().Unix(),
	})
}

func (h *Handler) loadSecret(ctx context.Context, secretID string) (*state.StoredSecret, error) {
	if strings.HasPrefix(secretID, "arn:") {
		return h.Store.GetSecretByARN(ctx, secretID)
	}
	return h.Store.GetSecretByName(ctx, secretID)
}

func secretARN(region, accountID, name, suffix string) string {
	return fmt.Sprintf("arn:aws:secretsmanager:%s:%s:secret:%s-%s", region, accountID, name, suffix)
}

func resourceNotFound(id string) awserrors.Fault {
	return awserrors.ServiceFault(
		"ResourceNotFoundException",
		fmt.Sprintf("Secrets Manager can't find the specified secret: %s", id),
		http.StatusBadRequest,
		nil,
	)
}

func randomSuffix(n int) (string, error) {
	const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = chars[int(b[i])%len(chars)]
	}
	return string(b), nil
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func writeJSON(w http.ResponseWriter, protocol contracts.JSONProtocol, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", protocol.MediaType())
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func writeServiceError(w http.ResponseWriter, protocol contracts.JSONProtocol, fault awserrors.Fault) {
	awserrors.Write(w, protocol, serviceNS, fault)
}
