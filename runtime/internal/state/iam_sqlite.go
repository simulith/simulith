package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// CreateRole inserts an IAM role.
func (s *SQLiteStore) CreateRole(ctx context.Context, role StoredIAMRole) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO iam_roles (name, path, role_id, arn, assume_role_policy, description, max_session_duration, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		role.Name, role.Path, role.RoleID, role.ARN, role.AssumeRolePolicyDoc, role.Description, roleMaxSessionDuration(role), role.CreatedAt,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrIAMRoleAlreadyExists
	}
	return err
}

func roleMaxSessionDuration(role StoredIAMRole) int {
	if role.MaxSessionDuration <= 0 {
		return DefaultIAMMaxSessionDuration
	}
	return role.MaxSessionDuration
}

func scanRole(row scanner) (*StoredIAMRole, error) {
	var role StoredIAMRole
	if err := row.Scan(&role.Name, &role.Path, &role.RoleID, &role.ARN, &role.AssumeRolePolicyDoc, &role.Description, &role.MaxSessionDuration, &role.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrIAMRoleNotFound
		}
		return nil, err
	}
	return &role, nil
}

// GetRole loads a role by name.
func (s *SQLiteStore) GetRole(ctx context.Context, name string) (*StoredIAMRole, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT name, path, role_id, arn, assume_role_policy, description, max_session_duration, created_at FROM iam_roles WHERE name = ?`, name)
	return scanRole(row)
}

// ListRoles returns roles optionally filtered by name.
func (s *SQLiteStore) ListRoles(ctx context.Context, names []string) ([]StoredIAMRole, error) {
	query := `SELECT name, path, role_id, arn, assume_role_policy, description, max_session_duration, created_at FROM iam_roles`
	var args []any
	if len(names) > 0 {
		ph := make([]string, len(names))
		for i, n := range names {
			ph[i] = "?"
			args = append(args, n)
		}
		query += " WHERE name IN (" + strings.Join(ph, ",") + ")"
	}
	query += " ORDER BY name"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredIAMRole
	for rows.Next() {
		role, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *role)
	}
	return out, rows.Err()
}

// UpdateRole applies optional field updates to an existing role.
func (s *SQLiteStore) UpdateRole(ctx context.Context, name string, updates IAMRoleUpdates) (*StoredIAMRole, error) {
	role, err := s.GetRole(ctx, name)
	if err != nil {
		return nil, err
	}
	if updates.MaxSessionDuration != nil {
		role.MaxSessionDuration = *updates.MaxSessionDuration
	}
	if updates.Description != nil {
		role.Description = *updates.Description
	}
	if updates.AssumeRolePolicyDoc != nil {
		role.AssumeRolePolicyDoc = *updates.AssumeRolePolicyDoc
	}
	_, err = s.db.ExecContext(ctx, `
UPDATE iam_roles
SET assume_role_policy = ?, description = ?, max_session_duration = ?
WHERE name = ?`,
		role.AssumeRolePolicyDoc, role.Description, roleMaxSessionDuration(*role), name,
	)
	if err != nil {
		return nil, err
	}
	return role, nil
}

// DeleteRole removes a role when it has no attachments or inline policies.
func (s *SQLiteStore) DeleteRole(ctx context.Context, name string) error {
	n, err := s.CountRoleAttachments(ctx, name)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrIAMDeleteConflict
	}
	inline, err := s.CountRoleInlinePolicies(ctx, name)
	if err != nil {
		return err
	}
	if inline > 0 {
		return ErrIAMDeleteConflict
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM iam_role_tags WHERE role_name = ?`, name); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM iam_roles WHERE name = ?`, name)
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return ErrIAMRoleNotFound
	}
	return nil
}

// CreatePolicy inserts a managed policy.
func (s *SQLiteStore) CreatePolicy(ctx context.Context, policy StoredIAMPolicy) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO iam_policies (name, path, policy_id, arn, document, description, default_version_id, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		policy.Name, policy.Path, policy.PolicyID, policy.ARN, policy.Document, policy.Description,
		policy.DefaultVersionID, policy.CreatedAt, policy.UpdatedAt,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrIAMPolicyAlreadyExists
	}
	return err
}

func scanPolicy(row scanner) (*StoredIAMPolicy, error) {
	var p StoredIAMPolicy
	if err := row.Scan(&p.Name, &p.Path, &p.PolicyID, &p.ARN, &p.Document, &p.Description, &p.DefaultVersionID, &p.CreatedAt, &p.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrIAMPolicyNotFound
		}
		return nil, err
	}
	return &p, nil
}

// GetPolicyByARN loads a policy by ARN.
func (s *SQLiteStore) GetPolicyByARN(ctx context.Context, arn string) (*StoredIAMPolicy, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT name, path, policy_id, arn, document, description, default_version_id, created_at, updated_at FROM iam_policies WHERE arn = ?`, arn)
	return scanPolicy(row)
}

// GetPolicyByName loads a policy by name.
func (s *SQLiteStore) GetPolicyByName(ctx context.Context, name string) (*StoredIAMPolicy, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT name, path, policy_id, arn, document, description, default_version_id, created_at, updated_at FROM iam_policies WHERE name = ?`, name)
	return scanPolicy(row)
}

// DeletePolicy removes a policy when unused.
func (s *SQLiteStore) DeletePolicy(ctx context.Context, name string) error {
	p, err := s.GetPolicyByName(ctx, name)
	if err != nil {
		return err
	}
	n, err := s.CountPolicyAttachments(ctx, p.ARN)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrIAMDeleteConflict
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM iam_policy_tags WHERE policy_arn = ?`, p.ARN); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM iam_policies WHERE name = ?`, name)
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return ErrIAMPolicyNotFound
	}
	return nil
}

// AttachRolePolicy links a managed policy to a role.
func (s *SQLiteStore) AttachRolePolicy(ctx context.Context, att StoredIAMRolePolicyAttachment) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO iam_role_policy_attachments (role_name, policy_arn) VALUES (?, ?)`,
		att.RoleName, att.PolicyARN,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrIAMAttachmentAlreadyExists
	}
	return err
}

// DetachRolePolicy removes a role-policy link.
func (s *SQLiteStore) DetachRolePolicy(ctx context.Context, roleName, policyARN string) error {
	res, err := s.db.ExecContext(ctx, `
DELETE FROM iam_role_policy_attachments WHERE role_name = ? AND policy_arn = ?`, roleName, policyARN)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrIAMAttachmentNotFound
	}
	return nil
}

// ListAttachedRolePolicies lists attachments for a role.
func (s *SQLiteStore) ListAttachedRolePolicies(ctx context.Context, roleName string) ([]StoredIAMRolePolicyAttachment, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT role_name, policy_arn FROM iam_role_policy_attachments WHERE role_name = ? ORDER BY policy_arn`, roleName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredIAMRolePolicyAttachment
	for rows.Next() {
		var att StoredIAMRolePolicyAttachment
		if err := rows.Scan(&att.RoleName, &att.PolicyARN); err != nil {
			return nil, err
		}
		out = append(out, att)
	}
	return out, rows.Err()
}

// CountRoleAttachments returns attachment count for a role.
func (s *SQLiteStore) CountRoleAttachments(ctx context.Context, roleName string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM iam_role_policy_attachments WHERE role_name = ?`, roleName).Scan(&n)
	return n, err
}

// CountPolicyAttachments returns attachment count for a policy ARN.
func (s *SQLiteStore) CountPolicyAttachments(ctx context.Context, policyARN string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM iam_role_policy_attachments WHERE policy_arn = ?`, policyARN).Scan(&n)
	return n, err
}

// PutRolePolicy upserts an inline role policy document.
func (s *SQLiteStore) PutRolePolicy(ctx context.Context, policy StoredIAMRoleInlinePolicy) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO iam_role_inline_policies (role_name, policy_name, document)
VALUES (?, ?, ?)
ON CONFLICT(role_name, policy_name) DO UPDATE SET document = excluded.document`,
		policy.RoleName, policy.PolicyName, policy.Document,
	)
	return err
}

// GetRolePolicy loads an inline role policy.
func (s *SQLiteStore) GetRolePolicy(ctx context.Context, roleName, policyName string) (*StoredIAMRoleInlinePolicy, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT role_name, policy_name, document FROM iam_role_inline_policies
WHERE role_name = ? AND policy_name = ?`, roleName, policyName)
	var p StoredIAMRoleInlinePolicy
	if err := row.Scan(&p.RoleName, &p.PolicyName, &p.Document); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrIAMInlinePolicyNotFound
		}
		return nil, err
	}
	return &p, nil
}

// DeleteRolePolicy removes an inline role policy.
func (s *SQLiteStore) DeleteRolePolicy(ctx context.Context, roleName, policyName string) error {
	res, err := s.db.ExecContext(ctx, `
DELETE FROM iam_role_inline_policies WHERE role_name = ? AND policy_name = ?`, roleName, policyName)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrIAMInlinePolicyNotFound
	}
	return nil
}

// ListRolePolicies lists inline policy names for a role.
func (s *SQLiteStore) ListRolePolicies(ctx context.Context, roleName string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT policy_name FROM iam_role_inline_policies WHERE role_name = ? ORDER BY policy_name`, roleName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

// CountRoleInlinePolicies returns inline policy count for a role.
func (s *SQLiteStore) CountRoleInlinePolicies(ctx context.Context, roleName string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM iam_role_inline_policies WHERE role_name = ?`, roleName).Scan(&n)
	return n, err
}

// TagRole merges tags onto an existing role.
func (s *SQLiteStore) TagRole(ctx context.Context, roleName string, tags map[string]string) error {
	if _, err := s.GetRole(ctx, roleName); err != nil {
		return err
	}
	for k, v := range tags {
		if strings.TrimSpace(k) == "" {
			continue
		}
		_, err := s.db.ExecContext(ctx, `
INSERT INTO iam_role_tags (role_name, tag_key, tag_value) VALUES (?, ?, ?)
ON CONFLICT(role_name, tag_key) DO UPDATE SET tag_value = excluded.tag_value`,
			roleName, k, v,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// ListRoleTags returns role tags sorted by key in the result map iteration order from SQL ORDER BY.
func (s *SQLiteStore) ListRoleTags(ctx context.Context, roleName string) (map[string]string, error) {
	if _, err := s.GetRole(ctx, roleName); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT tag_key, tag_value FROM iam_role_tags WHERE role_name = ? ORDER BY tag_key`, roleName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// UntagRole removes tag keys from a role (missing keys are ignored).
func (s *SQLiteStore) UntagRole(ctx context.Context, roleName string, tagKeys []string) error {
	if _, err := s.GetRole(ctx, roleName); err != nil {
		return err
	}
	for _, k := range tagKeys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if _, err := s.db.ExecContext(ctx, `DELETE FROM iam_role_tags WHERE role_name = ? AND tag_key = ?`, roleName, k); err != nil {
			return err
		}
	}
	return nil
}

// TagPolicy merges tags onto an existing customer managed policy.
func (s *SQLiteStore) TagPolicy(ctx context.Context, policyARN string, tags map[string]string) error {
	if _, err := s.GetPolicyByARN(ctx, policyARN); err != nil {
		return err
	}
	for k, v := range tags {
		if strings.TrimSpace(k) == "" {
			continue
		}
		_, err := s.db.ExecContext(ctx, `
INSERT INTO iam_policy_tags (policy_arn, tag_key, tag_value) VALUES (?, ?, ?)
ON CONFLICT(policy_arn, tag_key) DO UPDATE SET tag_value = excluded.tag_value`,
			policyARN, k, v,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// ListPolicyTags returns policy tags for an ARN.
func (s *SQLiteStore) ListPolicyTags(ctx context.Context, policyARN string) (map[string]string, error) {
	if _, err := s.GetPolicyByARN(ctx, policyARN); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
SELECT tag_key, tag_value FROM iam_policy_tags WHERE policy_arn = ? ORDER BY tag_key`, policyARN)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// UntagPolicy removes tag keys from a policy ARN.
func (s *SQLiteStore) UntagPolicy(ctx context.Context, policyARN string, tagKeys []string) error {
	if _, err := s.GetPolicyByARN(ctx, policyARN); err != nil {
		return err
	}
	for _, k := range tagKeys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if _, err := s.db.ExecContext(ctx, `DELETE FROM iam_policy_tags WHERE policy_arn = ? AND tag_key = ?`, policyARN, k); err != nil {
			return err
		}
	}
	return nil
}

// ClearIAM removes all IAM rows.
func (s *SQLiteStore) ClearIAM(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		`DELETE FROM iam_role_inline_policies`,
		`DELETE FROM iam_role_policy_attachments`,
		`DELETE FROM iam_role_tags`,
		`DELETE FROM iam_policy_tags`,
		`DELETE FROM iam_policies`,
		`DELETE FROM iam_roles`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return tx.Commit()
}
