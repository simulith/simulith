package dynamodb

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	continuousBackupsEnabled  = "ENABLED"
	continuousBackupsDisabled = "DISABLED"
	pitrEnabled               = "ENABLED"
	pitrDisabled              = "DISABLED"
)

// PointInTimeRecoverySpecification is the UpdateContinuousBackups request subset.
type PointInTimeRecoverySpecification struct {
	PointInTimeRecoveryEnabled *bool `json:"PointInTimeRecoveryEnabled"`
}

// UpdateContinuousBackupsInput is the AWS UpdateContinuousBackups request body.
type UpdateContinuousBackupsInput struct {
	TableName                        string                            `json:"TableName"`
	PointInTimeRecoverySpecification *PointInTimeRecoverySpecification `json:"PointInTimeRecoverySpecification"`
}

// DescribeContinuousBackupsInput is the AWS DescribeContinuousBackups request body.
type DescribeContinuousBackupsInput struct {
	TableName string `json:"TableName"`
}

func parseUpdateContinuousBackupsInput(body []byte) (UpdateContinuousBackupsInput, error) {
	var input UpdateContinuousBackupsInput
	if err := json.Unmarshal(body, &input); err != nil {
		return UpdateContinuousBackupsInput{}, errors.New("invalid UpdateContinuousBackups request")
	}
	return input, nil
}

func parseDescribeContinuousBackupsInput(body []byte) (DescribeContinuousBackupsInput, error) {
	var input DescribeContinuousBackupsInput
	if err := json.Unmarshal(body, &input); err != nil {
		return DescribeContinuousBackupsInput{}, errors.New("invalid DescribeContinuousBackups request")
	}
	return input, nil
}

func validateUpdateContinuousBackupsInput(input UpdateContinuousBackupsInput) error {
	if normalizeTableName(input.TableName) == "" {
		return errors.New("TableName is required")
	}
	if input.PointInTimeRecoverySpecification == nil || input.PointInTimeRecoverySpecification.PointInTimeRecoveryEnabled == nil {
		return errors.New("PointInTimeRecoverySpecification.PointInTimeRecoveryEnabled is required")
	}
	return nil
}

func (h *Handler) describeContinuousBackups(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseDescribeContinuousBackupsInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	name := normalizeTableName(input.TableName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("TableName is required"))
		return
	}

	stored, err := h.loadStoredTableBlob(name)
	if err != nil {
		writeTableNotFoundIfMissing(w, op, err)
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"ContinuousBackupsDescription": buildContinuousBackupsDescription(stored),
	})
}

func (h *Handler) updateContinuousBackups(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseUpdateContinuousBackupsInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	if err := validateUpdateContinuousBackupsInput(input); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	name := normalizeTableName(input.TableName)
	stored, err := h.loadStoredTableBlob(name)
	if err != nil {
		writeTableNotFoundIfMissing(w, op, err)
		return
	}

	stored.PointInTimeRecoveryEnabled = *input.PointInTimeRecoverySpecification.PointInTimeRecoveryEnabled
	if err := h.saveStoredTableBlob(context.Background(), name, stored); err != nil {
		if errors.Is(err, state.ErrTableNotFound) {
			writeTableNotFound(w, op)
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store table metadata"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"ContinuousBackupsDescription": buildContinuousBackupsDescription(stored),
	})
}

func buildContinuousBackupsDescription(stored storedTable) map[string]any {
	desc := map[string]any{
		"ContinuousBackupsStatus": continuousBackupsEnabled,
	}
	pitr := map[string]any{}
	if stored.PointInTimeRecoveryEnabled {
		now := time.Now().UTC()
		pitr["PointInTimeRecoveryStatus"] = pitrEnabled
		pitr["EarliestRestorableDateTime"] = awsEpochSeconds(now.Add(-35 * 24 * time.Hour))
		pitr["LatestRestorableDateTime"] = awsEpochSeconds(now.Add(-5 * time.Minute))
	} else {
		pitr["PointInTimeRecoveryStatus"] = pitrDisabled
	}
	desc["PointInTimeRecoveryDescription"] = pitr
	return desc
}

func awsEpochSeconds(t time.Time) float64 {
	return float64(t.Unix()) + float64(t.Nanosecond())/1e9
}

func writeTableNotFoundIfMissing(w http.ResponseWriter, op contracts.Operation, err error) {
	if errors.Is(err, state.ErrTableNotFound) {
		writeTableNotFound(w, op)
		return
	}
	writeServiceError(w, op.Protocol, awserrors.Validation("failed to load table metadata"))
}

func writeTableNotFound(w http.ResponseWriter, op contracts.Operation) {
	writeServiceError(w, op.Protocol, awserrors.ServiceFault(
		"ResourceNotFoundException",
		"Cannot do operations on a non-existent table",
		http.StatusBadRequest,
		nil,
	))
}
