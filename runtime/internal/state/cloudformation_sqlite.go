package state

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

func encodeCFNParameters(params []StoredCFNParameter) (string, error) {
	if len(params) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(params)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func decodeCFNParameters(raw string) ([]StoredCFNParameter, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var params []StoredCFNParameter
	if err := json.Unmarshal([]byte(raw), &params); err != nil {
		return nil, err
	}
	return params, nil
}

func encodeCFNCapabilities(caps []string) (string, error) {
	if len(caps) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(caps)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func decodeCFNCapabilities(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var caps []string
	if err := json.Unmarshal([]byte(raw), &caps); err != nil {
		return nil, err
	}
	return caps, nil
}

func scanCFNStack(row scanner) (*StoredCFNStack, error) {
	var stack StoredCFNStack
	var paramsJSON, capsJSON string
	var disableRollback int
	if err := row.Scan(
		&stack.StackID, &stack.StackName, &stack.StackARN, &stack.TemplateBody,
		&paramsJSON, &capsJSON, &disableRollback, &stack.Status, &stack.StatusReason,
		&stack.CreationTime, &stack.LastUpdatedTime, &stack.ParentStackName, &stack.RootStackName,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrCFNStackNotFound
		}
		return nil, err
	}
	stack.DisableRollback = disableRollback != 0
	params, err := decodeCFNParameters(paramsJSON)
	if err != nil {
		return nil, err
	}
	stack.Parameters = params
	caps, err := decodeCFNCapabilities(capsJSON)
	if err != nil {
		return nil, err
	}
	stack.Capabilities = caps
	return &stack, nil
}

// CreateStack inserts a CloudFormation stack.
func (s *SQLiteStore) CreateStack(ctx context.Context, stack StoredCFNStack) error {
	paramsJSON, err := encodeCFNParameters(stack.Parameters)
	if err != nil {
		return err
	}
	capsJSON, err := encodeCFNCapabilities(stack.Capabilities)
	if err != nil {
		return err
	}
	disable := 0
	if stack.DisableRollback {
		disable = 1
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO cfn_stacks (
	stack_id, stack_name, stack_arn, template_body, parameters_json, capabilities_json,
	disable_rollback, status, status_reason, creation_time, last_updated_time,
	parent_stack_name, root_stack_name
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		stack.StackID, stack.StackName, stack.StackARN, stack.TemplateBody,
		paramsJSON, capsJSON, disable, stack.Status, stack.StatusReason,
		stack.CreationTime, stack.LastUpdatedTime,
		stack.ParentStackName, stack.RootStackName,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrCFNStackAlreadyExists
	}
	return err
}

// GetStack loads a stack by name, ARN, or stack ID.
func (s *SQLiteStore) GetStack(ctx context.Context, id string) (*StoredCFNStack, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT stack_id, stack_name, stack_arn, template_body, parameters_json, capabilities_json,
	disable_rollback, status, status_reason, creation_time, last_updated_time,
	parent_stack_name, root_stack_name
FROM cfn_stacks WHERE stack_name = ? OR stack_arn = ? OR stack_id = ?`, id, id, id)
	return scanCFNStack(row)
}

// ListStacks returns stacks optionally filtered by name.
func (s *SQLiteStore) ListStacks(ctx context.Context, names []string) ([]StoredCFNStack, error) {
	query := `
SELECT stack_id, stack_name, stack_arn, template_body, parameters_json, capabilities_json,
	disable_rollback, status, status_reason, creation_time, last_updated_time,
	parent_stack_name, root_stack_name
FROM cfn_stacks`
	var args []any
	if len(names) > 0 {
		var conditions []string
		for _, n := range names {
			conditions = append(conditions, "(stack_name = ? OR stack_arn = ? OR stack_id = ?)")
			args = append(args, n, n, n)
		}
		query += " WHERE " + strings.Join(conditions, " OR ")
	}
	query += " ORDER BY stack_name"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredCFNStack
	for rows.Next() {
		stack, err := scanCFNStack(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *stack)
	}
	return out, rows.Err()
}

// UpdateStack replaces template/parameters and status for an existing stack.
func (s *SQLiteStore) UpdateStack(ctx context.Context, name string, templateBody string, parameters []StoredCFNParameter, status, statusReason, lastUpdated string) (*StoredCFNStack, error) {
	stack, err := s.GetStack(ctx, name)
	if err != nil {
		return nil, err
	}
	paramsJSON, err := encodeCFNParameters(parameters)
	if err != nil {
		return nil, err
	}
	_, err = s.db.ExecContext(ctx, `
UPDATE cfn_stacks
SET template_body = ?, parameters_json = ?, status = ?, status_reason = ?, last_updated_time = ?
WHERE stack_name = ?`,
		templateBody, paramsJSON, status, statusReason, lastUpdated, name,
	)
	if err != nil {
		return nil, err
	}
	stack.TemplateBody = templateBody
	stack.Parameters = parameters
	stack.Status = status
	stack.StatusReason = statusReason
	stack.LastUpdatedTime = lastUpdated
	return stack, nil
}

// DeleteStack removes a stack and its events.
func (s *SQLiteStore) DeleteStack(ctx context.Context, name string) error {
	if _, err := s.GetStack(ctx, name); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM cfn_stack_events WHERE stack_name = ?`, name); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cfn_stack_resources WHERE stack_name = ?`, name); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cfn_stacks WHERE stack_name = ?`, name); err != nil {
		return err
	}
	return tx.Commit()
}

// AppendStackEvent records a stack event.
func (s *SQLiteStore) AppendStackEvent(ctx context.Context, event StoredCFNStackEvent) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO cfn_stack_events (
	event_id, stack_id, stack_name, timestamp, resource_status, resource_type,
	logical_resource_id, physical_resource_id, resource_status_reason
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		event.EventID, event.StackID, event.StackName, event.Timestamp, event.ResourceStatus,
		event.ResourceType, event.LogicalResourceID, event.PhysicalResourceID, event.ResourceStatusReason,
	)
	return err
}

// ListStackEvents returns events for a stack newest first.
func (s *SQLiteStore) ListStackEvents(ctx context.Context, stackName string) ([]StoredCFNStackEvent, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT event_id, stack_id, stack_name, timestamp, resource_status, resource_type,
	logical_resource_id, physical_resource_id, resource_status_reason
FROM cfn_stack_events
WHERE stack_name = ?
ORDER BY timestamp DESC, event_id DESC`, stackName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredCFNStackEvent
	for rows.Next() {
		var ev StoredCFNStackEvent
		if err := rows.Scan(
			&ev.EventID, &ev.StackID, &ev.StackName, &ev.Timestamp, &ev.ResourceStatus,
			&ev.ResourceType, &ev.LogicalResourceID, &ev.PhysicalResourceID, &ev.ResourceStatusReason,
		); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// PutStackResource inserts or replaces a stack resource row.
func (s *SQLiteStore) PutStackResource(ctx context.Context, res StoredCFNStackResource) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO cfn_stack_resources (
	stack_name, logical_resource_id, physical_resource_id, resource_type, status, status_reason, properties_json
) VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(stack_name, logical_resource_id) DO UPDATE SET
	physical_resource_id = excluded.physical_resource_id,
	resource_type = excluded.resource_type,
	status = excluded.status,
	status_reason = excluded.status_reason,
	properties_json = excluded.properties_json`,
		res.StackName, res.LogicalResourceID, res.PhysicalResourceID, res.ResourceType,
		res.Status, res.StatusReason, res.PropertiesJSON,
	)
	return err
}

// ListStackResources returns resources for a stack.
func (s *SQLiteStore) ListStackResources(ctx context.Context, stackName string) ([]StoredCFNStackResource, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT stack_name, logical_resource_id, physical_resource_id, resource_type, status, status_reason, properties_json
FROM cfn_stack_resources
WHERE stack_name = ?
ORDER BY logical_resource_id`, stackName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredCFNStackResource
	for rows.Next() {
		var res StoredCFNStackResource
		if err := rows.Scan(
			&res.StackName, &res.LogicalResourceID, &res.PhysicalResourceID, &res.ResourceType,
			&res.Status, &res.StatusReason, &res.PropertiesJSON,
		); err != nil {
			return nil, err
		}
		out = append(out, res)
	}
	return out, rows.Err()
}

// DeleteStackResources removes all resource rows for a stack.
func (s *SQLiteStore) DeleteStackResources(ctx context.Context, stackName string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM cfn_stack_resources WHERE stack_name = ?`, stackName)
	return err
}

// ClearCloudFormation removes all CloudFormation stacks and events.
func (s *SQLiteStore) ClearCloudFormation(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM cfn_stack_events`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cfn_stack_resources`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cfn_stacks`); err != nil {
		return err
	}
	return tx.Commit()
}
