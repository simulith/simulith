package dynamodb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

const serviceNS = "com.amazonaws.dynamodb"

// Handler serves DynamoDB operations backed by local table metadata storage.
type Handler struct {
	Store  state.DynamoDBStore
	Region string
}

// NewHandler builds a DynamoDB handler.
func NewHandler(store state.DynamoDBStore, region string) *Handler {
	return &Handler{Store: store, Region: region}
}

// ServeOperation handles a DynamoDB operation when supported.
func (h *Handler) ServeOperation(w http.ResponseWriter, op contracts.Operation, body []byte) bool {
	switch op.Name {
	case "CreateTable":
		h.createTable(w, op, body)
		return true
	case "DescribeTable":
		h.describeTable(w, op, body)
		return true
	case "DeleteTable":
		h.deleteTable(w, op, body)
		return true
	case "ListTables":
		h.listTables(w, op, body)
		return true
	case "UpdateTable":
		h.updateTable(w, op, body)
		return true
	case "PutItem":
		h.putItem(w, op, body)
		return true
	case "BatchWriteItem":
		h.batchWriteItem(w, op, body)
		return true
	case "BatchGetItem":
		h.batchGetItem(w, op, body)
		return true
	case "TransactWriteItems":
		h.transactWriteItems(w, op, body)
		return true
	case "TransactGetItems":
		h.transactGetItems(w, op, body)
		return true
	case "GetItem":
		h.getItem(w, op, body)
		return true
	case "Query":
		h.query(w, op, body)
		return true
	case "Scan":
		h.scan(w, op, body)
		return true
	case "UpdateItem":
		h.updateItem(w, op, body)
		return true
	case "DeleteItem":
		h.deleteItem(w, op, body)
		return true
	case "TagResource":
		h.tagResource(w, op, body)
		return true
	case "UntagResource":
		h.untagResource(w, op, body)
		return true
	case "ListTagsOfResource":
		h.listTagsOfResource(w, op, body)
		return true
	case "DescribeContinuousBackups":
		h.describeContinuousBackups(w, op, body)
		return true
	case "UpdateContinuousBackups":
		h.updateContinuousBackups(w, op, body)
		return true
	default:
		return false
	}
}

func (h *Handler) createTable(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseCreateTableInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	if err := ValidateCreateTableInput(input); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	name := normalizeTableName(input.TableName)
	now := time.Now().UTC()
	tableID, err := newTableID()
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to allocate table id"))
		return
	}
	desc := buildTableDescription(input, h.Region, tableID, now)
	var opened *state.StoredDynamoDBStream
	if streamEnabled(desc.StreamSpecification) {
		row, err := h.assignStream(&desc)
		if err != nil {
			writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
			return
		}
		opened = &row
	} else {
		desc.StreamSpecification = nil
	}
	raw, err := marshalStoredTableBlob(buildStoredTable(desc, input.Tags))
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to serialize table metadata"))
		return
	}

	ctx := context.Background()
	if err := h.Store.PutTable(ctx, name, raw); err != nil {
		if errors.Is(err, state.ErrTableExists) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"TableAlreadyExistsException",
				"Table already exists: "+name,
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store table metadata"))
		return
	}
	if opened != nil {
		if err := h.Store.PutDynamoDBStream(ctx, *opened); err != nil {
			_ = h.Store.DeleteTable(ctx, name)
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to store stream"))
			return
		}
	}

	writeJSON(w, op.Protocol, map[string]any{
		"TableDescription": desc,
	})
}

func (h *Handler) describeTable(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseDescribeTableInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	name := normalizeTableName(input.TableName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("TableName is required"))
		return
	}

	raw, err := h.Store.GetTable(context.Background(), name)
	if err != nil {
		if errors.Is(err, state.ErrTableNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Cannot do operations on a non-existent table",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load table metadata"))
		return
	}

	desc, err := unmarshalStoredTable(raw)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("corrupt table metadata"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"Table": normalizeTableDescriptionForResponse(desc),
	})
}

func (h *Handler) loadTableDescription(name string) (TableDescription, error) {
	raw, err := h.Store.GetTable(context.Background(), name)
	if err != nil {
		return TableDescription{}, err
	}
	return unmarshalStoredTable(raw)
}

func (h *Handler) putItem(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parsePutItemInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	tableName := normalizeTableName(input.TableName)
	if tableName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("TableName is required"))
		return
	}

	desc, err := h.loadTableDescription(tableName)
	if err != nil {
		if errors.Is(err, state.ErrTableNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Cannot do operations on a non-existent table",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load table metadata"))
		return
	}

	itemKey, itemJSON, err := validatePutItemInput(input, desc)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	existing, found, err := h.loadItemAttrs(tableName, itemKey)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load item"))
		return
	}
	if err := checkWriteCondition(
		input.ConditionExpression,
		input.ExpressionAttributeNames,
		input.ExpressionAttributeValues,
		existing,
	); err != nil {
		if errors.Is(err, errConditionalCheckFailed) {
			writeServiceError(w, op.Protocol, conditionalCheckFailedFault())
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	if err := h.Store.PutItem(context.Background(), tableName, itemKey, itemJSON); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store item"))
		return
	}
	var after map[string]json.RawMessage
	if err := json.Unmarshal(itemJSON, &after); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to append stream record"))
		return
	}
	eventName := "INSERT"
	if found {
		eventName = "MODIFY"
	}
	if err := h.emitStreamRecord(desc, eventName, existing, found, after); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to append stream record"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) getItem(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseGetItemInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	tableName := normalizeTableName(input.TableName)
	if tableName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("TableName is required"))
		return
	}

	desc, err := h.loadTableDescription(tableName)
	if err != nil {
		if errors.Is(err, state.ErrTableNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Cannot do operations on a non-existent table",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load table metadata"))
		return
	}

	itemKey, err := validateGetItemKey(input, desc)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	projectNames, err := parseOptionalProjectionExpression(input.ProjectionExpression, input.ExpressionAttributeNames)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	itemJSON, err := h.Store.GetItem(context.Background(), tableName, itemKey)
	if err != nil {
		if errors.Is(err, state.ErrItemNotFound) {
			writeJSON(w, op.Protocol, map[string]any{})
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load item"))
		return
	}

	item, err := itemMapFromStoredJSON(itemJSON, projectNames)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"Item": item,
	})
}

func (h *Handler) query(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseQueryInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	tableName := normalizeTableName(input.TableName)
	if tableName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("TableName is required"))
		return
	}

	desc, err := h.loadTableDescription(tableName)
	if err != nil {
		if errors.Is(err, state.ErrTableNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Cannot do operations on a non-existent table",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load table metadata"))
		return
	}

	items, err := h.loadTableItems(tableName)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load items"))
		return
	}

	out, err := executeQuery(input, desc, items)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	writeJSON(w, op.Protocol, out)
}

func (h *Handler) scan(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseScanInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	tableName := normalizeTableName(input.TableName)
	if tableName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("TableName is required"))
		return
	}

	desc, err := h.loadTableDescription(tableName)
	if err != nil {
		if errors.Is(err, state.ErrTableNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Cannot do operations on a non-existent table",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load table metadata"))
		return
	}

	items, err := h.loadTableItems(tableName)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load items"))
		return
	}

	out, err := executeScan(input, desc, items)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	writeJSON(w, op.Protocol, out)
}

func (h *Handler) updateItem(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseUpdateItemInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	tableName := normalizeTableName(input.TableName)
	if tableName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("TableName is required"))
		return
	}

	desc, err := h.loadTableDescription(tableName)
	if err != nil {
		if errors.Is(err, state.ErrTableNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Cannot do operations on a non-existent table",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load table metadata"))
		return
	}

	out, err := h.executeUpdateItem(input, desc)
	if err != nil {
		if errors.Is(err, errConditionalCheckFailed) {
			writeServiceError(w, op.Protocol, conditionalCheckFailedFault())
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	writeJSON(w, op.Protocol, out)
}

func (h *Handler) deleteItem(w http.ResponseWriter, op contracts.Operation, body []byte) {
	input, err := parseDeleteItemInput(body)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}

	tableName := normalizeTableName(input.TableName)
	if tableName == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("TableName is required"))
		return
	}

	desc, err := h.loadTableDescription(tableName)
	if err != nil {
		if errors.Is(err, state.ErrTableNotFound) {
			writeServiceError(w, op.Protocol, awserrors.ServiceFault(
				"ResourceNotFoundException",
				"Cannot do operations on a non-existent table",
				http.StatusBadRequest,
				nil,
			))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load table metadata"))
		return
	}

	out, err := h.executeDeleteItem(input, desc)
	if err != nil {
		if errors.Is(err, errConditionalCheckFailed) {
			writeServiceError(w, op.Protocol, conditionalCheckFailedFault())
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	writeJSON(w, op.Protocol, out)
}

func writeJSON(w http.ResponseWriter, protocol contracts.JSONProtocol, payload any) {
	data, _ := json.Marshal(payload)
	w.Header().Set("Content-Type", protocol.MediaType())
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func writeServiceError(w http.ResponseWriter, protocol contracts.JSONProtocol, fault awserrors.Fault) {
	awserrors.Write(w, protocol, serviceNS, fault)
}

func newTableID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
