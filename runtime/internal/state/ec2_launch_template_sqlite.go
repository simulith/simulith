package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

const ec2LaunchTemplateCols = `launch_template_id, launch_template_name, default_version, latest_version,
	image_id, instance_type, key_name, security_group_ids_json, user_data, tags_json, created_at`

func scanLaunchTemplate(row scanner) (*StoredEC2LaunchTemplate, error) {
	var lt StoredEC2LaunchTemplate
	var sgJSON, tagsJSON string
	if err := row.Scan(
		&lt.LaunchTemplateID, &lt.LaunchTemplateName, &lt.DefaultVersion, &lt.LatestVersion,
		&lt.ImageID, &lt.InstanceType, &lt.KeyName, &sgJSON, &lt.UserData, &tagsJSON, &lt.CreatedAt,
	); err != nil {
		return nil, err
	}
	var err error
	lt.SecurityGroupIDs, err = decodeStringSlice(sgJSON)
	if err != nil {
		return nil, err
	}
	lt.Tags, err = decodeTags(tagsJSON)
	if err != nil {
		return nil, err
	}
	return &lt, nil
}

// CreateEC2LaunchTemplate inserts a launch template row.
func (s *SQLiteStore) CreateEC2LaunchTemplate(ctx context.Context, lt StoredEC2LaunchTemplate) error {
	sgJSON, err := encodeStringSlice(lt.SecurityGroupIDs)
	if err != nil {
		return err
	}
	tagsJSON, err := encodeTags(lt.Tags)
	if err != nil {
		return err
	}
	if lt.DefaultVersion == 0 {
		lt.DefaultVersion = 1
	}
	if lt.LatestVersion == 0 {
		lt.LatestVersion = 1
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO ec2_launch_templates (`+ec2LaunchTemplateCols+`)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		lt.LaunchTemplateID, lt.LaunchTemplateName, lt.DefaultVersion, lt.LatestVersion,
		lt.ImageID, lt.InstanceType, lt.KeyName, sgJSON, lt.UserData, tagsJSON, lt.CreatedAt,
	)
	return err
}

// GetEC2LaunchTemplate loads a launch template by id and/or name.
func (s *SQLiteStore) GetEC2LaunchTemplate(ctx context.Context, id, name string) (*StoredEC2LaunchTemplate, error) {
	id = strings.TrimSpace(id)
	name = strings.TrimSpace(name)
	if id == "" && name == "" {
		return nil, ErrEC2InvalidParameter
	}
	var row *sql.Row
	switch {
	case id != "":
		row = s.db.QueryRowContext(ctx, `SELECT `+ec2LaunchTemplateCols+` FROM ec2_launch_templates WHERE launch_template_id = ?`, id)
	case name != "":
		row = s.db.QueryRowContext(ctx, `SELECT `+ec2LaunchTemplateCols+` FROM ec2_launch_templates WHERE launch_template_name = ?`, name)
	}
	lt, err := scanLaunchTemplate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrEC2LaunchTemplateNotFound
	}
	return lt, err
}

// ListEC2LaunchTemplates lists launch templates with optional id/name filters.
func (s *SQLiteStore) ListEC2LaunchTemplates(ctx context.Context, ids, names []string) ([]StoredEC2LaunchTemplate, error) {
	q := `SELECT ` + ec2LaunchTemplateCols + ` FROM ec2_launch_templates`
	var args []any
	var where []string
	if len(ids) > 0 {
		placeholders := strings.Repeat("?,", len(ids))
		placeholders = placeholders[:len(placeholders)-1]
		where = append(where, "launch_template_id IN ("+placeholders+")")
		for _, id := range ids {
			args = append(args, id)
		}
	}
	if len(names) > 0 {
		placeholders := strings.Repeat("?,", len(names))
		placeholders = placeholders[:len(placeholders)-1]
		where = append(where, "launch_template_name IN ("+placeholders+")")
		for _, n := range names {
			args = append(args, n)
		}
	}
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY created_at"
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEC2LaunchTemplate
	for rows.Next() {
		lt, err := scanLaunchTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *lt)
	}
	return out, rows.Err()
}

// DeleteEC2LaunchTemplate removes a launch template by id or name.
func (s *SQLiteStore) DeleteEC2LaunchTemplate(ctx context.Context, id, name string) error {
	id = strings.TrimSpace(id)
	name = strings.TrimSpace(name)
	var res sql.Result
	var err error
	switch {
	case id != "":
		res, err = s.db.ExecContext(ctx, `DELETE FROM ec2_launch_templates WHERE launch_template_id = ?`, id)
	case name != "":
		res, err = s.db.ExecContext(ctx, `DELETE FROM ec2_launch_templates WHERE launch_template_name = ?`, name)
	default:
		return ErrEC2InvalidParameter
	}
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEC2LaunchTemplateNotFound
	}
	return nil
}