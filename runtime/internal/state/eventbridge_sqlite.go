package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

func normalizeEventBusName(name string) string {
	bus := strings.TrimSpace(name)
	if bus == "" {
		return DefaultEventBridgeBusName
	}
	return bus
}

// PutEventBus inserts a custom event bus.
func (s *SQLiteStore) PutEventBus(ctx context.Context, bus StoredEventBridgeBus) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO eventbridge_buses (name, arn, created_at) VALUES (?, ?, ?)`,
		bus.Name, bus.ARN, bus.CreatedAt,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrEventBridgeBusExists
	}
	return err
}

// GetEventBus loads an event bus by name.
func (s *SQLiteStore) GetEventBus(ctx context.Context, name string) (*StoredEventBridgeBus, error) {
	name = normalizeEventBusName(name)
	var bus StoredEventBridgeBus
	err := s.db.QueryRowContext(ctx, `
SELECT name, arn, created_at FROM eventbridge_buses WHERE name = ?`, name).
		Scan(&bus.Name, &bus.ARN, &bus.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEventBridgeBusNotFound
		}
		return nil, err
	}
	return &bus, nil
}

// ListEventBuses returns all buses sorted by name.
func (s *SQLiteStore) ListEventBuses(ctx context.Context) ([]StoredEventBridgeBus, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT name, arn, created_at FROM eventbridge_buses ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredEventBridgeBus
	for rows.Next() {
		var bus StoredEventBridgeBus
		if err := rows.Scan(&bus.Name, &bus.ARN, &bus.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, bus)
	}
	return out, rows.Err()
}

// DeleteEventBus removes a custom bus. Returns false if not found.
func (s *SQLiteStore) DeleteEventBus(ctx context.Context, name string) (bool, error) {
	name = strings.TrimSpace(name)
	if strings.EqualFold(name, DefaultEventBridgeBusName) {
		return false, nil
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM eventbridge_buses WHERE name = ?`, name)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// EnsureDefaultEventBus seeds the default bus if missing.
func (s *SQLiteStore) EnsureDefaultEventBus(ctx context.Context, arn, createdAt string) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO eventbridge_buses (name, arn, created_at) VALUES (?, ?, ?)
ON CONFLICT(name) DO NOTHING`,
		DefaultEventBridgeBusName, arn, createdAt,
	)
	return err
}

// PutRule inserts or replaces a rule on a bus.
func (s *SQLiteStore) PutRule(ctx context.Context, rule StoredEventBridgeRule) error {
	bus := normalizeEventBusName(rule.EventBusName)
	_, err := s.db.ExecContext(ctx, `
INSERT INTO eventbridge_rules (
	event_bus_name, name, arn, schedule_expression, event_pattern, state, description, last_invoked_at, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(event_bus_name, name) DO UPDATE SET
	arn = excluded.arn,
	schedule_expression = excluded.schedule_expression,
	event_pattern = excluded.event_pattern,
	state = excluded.state,
	description = excluded.description`,
		bus, rule.Name, rule.ARN, rule.ScheduleExpression, rule.EventPattern, rule.State, rule.Description, rule.LastInvokedAt, rule.CreatedAt,
	)
	return err
}

// GetRule loads a rule by bus and name.
func (s *SQLiteStore) GetRule(ctx context.Context, bus, name string) (*StoredEventBridgeRule, error) {
	bus = normalizeEventBusName(bus)
	return s.scanEventBridgeRule(s.db.QueryRowContext(ctx, `
SELECT event_bus_name, name, arn, schedule_expression, event_pattern, state, description, last_invoked_at, created_at
FROM eventbridge_rules WHERE event_bus_name = ? AND name = ?`, bus, name))
}

// ListRules returns rules on a bus. Empty bus returns all rules.
func (s *SQLiteStore) ListRules(ctx context.Context, bus string) ([]StoredEventBridgeRule, error) {
	bus = strings.TrimSpace(bus)
	var (
		rows *sql.Rows
		err  error
	)
	if bus == "" {
		rows, err = s.db.QueryContext(ctx, `
SELECT event_bus_name, name, arn, schedule_expression, event_pattern, state, description, last_invoked_at, created_at
FROM eventbridge_rules ORDER BY event_bus_name, name`)
	} else {
		rows, err = s.db.QueryContext(ctx, `
SELECT event_bus_name, name, arn, schedule_expression, event_pattern, state, description, last_invoked_at, created_at
FROM eventbridge_rules WHERE event_bus_name = ? ORDER BY name`, normalizeEventBusName(bus))
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredEventBridgeRule
	for rows.Next() {
		rule, err := scanEventBridgeRuleRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rule)
	}
	return out, rows.Err()
}

// DeleteRule removes a rule. Returns false if not found.
func (s *SQLiteStore) DeleteRule(ctx context.Context, bus, name string) (bool, error) {
	bus = normalizeEventBusName(bus)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
DELETE FROM eventbridge_targets WHERE event_bus_name = ? AND rule_name = ?`, bus, name); err != nil {
		return false, err
	}
	res, err := tx.ExecContext(ctx, `
DELETE FROM eventbridge_rules WHERE event_bus_name = ? AND name = ?`, bus, name)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return n > 0, nil
}

// SetRuleState updates ENABLED/DISABLED.
func (s *SQLiteStore) SetRuleState(ctx context.Context, bus, name, state string) error {
	bus = normalizeEventBusName(bus)
	res, err := s.db.ExecContext(ctx, `
UPDATE eventbridge_rules SET state = ? WHERE event_bus_name = ? AND name = ?`, state, bus, name)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEventBridgeRuleNotFound
	}
	return nil
}

// TouchRuleInvoked updates last_invoked_at after a schedule fire.
func (s *SQLiteStore) TouchRuleInvoked(ctx context.Context, bus, name, at string) error {
	bus = normalizeEventBusName(bus)
	res, err := s.db.ExecContext(ctx, `
UPDATE eventbridge_rules SET last_invoked_at = ? WHERE event_bus_name = ? AND name = ?`, at, bus, name)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEventBridgeRuleNotFound
	}
	return nil
}

// PutTargets upserts targets for a rule (replaces matching Ids).
func (s *SQLiteStore) PutTargets(ctx context.Context, bus, ruleName string, targets []StoredEventBridgeTarget) error {
	bus = normalizeEventBusName(bus)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, t := range targets {
		_, err := tx.ExecContext(ctx, `
INSERT INTO eventbridge_targets (event_bus_name, rule_name, target_id, arn, input_json)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(event_bus_name, rule_name, target_id) DO UPDATE SET
	arn = excluded.arn,
	input_json = excluded.input_json`,
			bus, ruleName, t.TargetID, t.ARN, t.InputJSON,
		)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListTargets returns targets for a rule on a bus.
func (s *SQLiteStore) ListTargets(ctx context.Context, bus, ruleName string) ([]StoredEventBridgeTarget, error) {
	bus = normalizeEventBusName(bus)
	rows, err := s.db.QueryContext(ctx, `
SELECT event_bus_name, rule_name, target_id, arn, input_json
FROM eventbridge_targets WHERE event_bus_name = ? AND rule_name = ? ORDER BY target_id`, bus, ruleName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StoredEventBridgeTarget
	for rows.Next() {
		var t StoredEventBridgeTarget
		if err := rows.Scan(&t.EventBusName, &t.RuleName, &t.TargetID, &t.ARN, &t.InputJSON); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// RemoveTargets deletes targets by id for a rule.
func (s *SQLiteStore) RemoveTargets(ctx context.Context, bus, ruleName string, ids []string) error {
	bus = normalizeEventBusName(bus)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `
DELETE FROM eventbridge_targets WHERE event_bus_name = ? AND rule_name = ? AND target_id = ?`, bus, ruleName, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ClearEventBridge removes all EventBridge rows.
func (s *SQLiteStore) ClearEventBridge(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM eventbridge_replays`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM eventbridge_archive_events`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM eventbridge_archives`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM eventbridge_targets`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM eventbridge_rules`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM eventbridge_buses WHERE name != ?`, DefaultEventBridgeBusName); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM schemas_discoverers`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM schemas_items`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM schemas_registries WHERE name != ?`, ManagedSchemasRegistryName); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) scanEventBridgeRule(row *sql.Row) (*StoredEventBridgeRule, error) {
	rule, err := scanEventBridgeRuleRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEventBridgeRuleNotFound
		}
		return nil, err
	}
	return &rule, nil
}

type ruleScanner interface {
	Scan(dest ...any) error
}

func scanEventBridgeRuleRow(row ruleScanner) (StoredEventBridgeRule, error) {
	var r StoredEventBridgeRule
	err := row.Scan(
		&r.EventBusName, &r.Name, &r.ARN, &r.ScheduleExpression, &r.EventPattern, &r.State, &r.Description,
		&r.LastInvokedAt, &r.CreatedAt,
	)
	return r, err
}
