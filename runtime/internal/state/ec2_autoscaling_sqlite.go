package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

const asgSelectCols = `auto_scaling_group_name, min_size, max_size, desired_capacity,
	launch_template_id, launch_template_name, launch_template_version, vpc_zone_identifier,
	subnet_ids_json, availability_zones_json, instance_ids_json, health_check_type,
	health_check_grace_period, default_cooldown, enabled_metrics_json, tags_json, created_at`

func scanASG(row scanner) (*StoredAutoScalingGroup, error) {
	var g StoredAutoScalingGroup
	var subnetsJSON, azJSON, instJSON, metricsJSON, tagsJSON string
	if err := row.Scan(
		&g.AutoScalingGroupName, &g.MinSize, &g.MaxSize, &g.DesiredCapacity,
		&g.LaunchTemplateID, &g.LaunchTemplateName, &g.LaunchTemplateVersion, &g.VPCZoneIdentifier,
		&subnetsJSON, &azJSON, &instJSON, &g.HealthCheckType,
		&g.HealthCheckGracePeriod, &g.DefaultCooldown, &metricsJSON, &tagsJSON, &g.CreatedAt,
	); err != nil {
		return nil, err
	}
	var err error
	g.SubnetIDs, err = decodeStringSlice(subnetsJSON)
	if err != nil {
		return nil, err
	}
	g.AvailabilityZones, err = decodeStringSlice(azJSON)
	if err != nil {
		return nil, err
	}
	g.InstanceIDs, err = decodeStringSlice(instJSON)
	if err != nil {
		return nil, err
	}
	g.EnabledMetrics, err = decodeStringSlice(metricsJSON)
	if err != nil {
		return nil, err
	}
	g.Tags, err = decodeTags(tagsJSON)
	if err != nil {
		return nil, err
	}
	return &g, nil
}

// CreateAutoScalingGroup inserts an Auto Scaling group.
func (s *SQLiteStore) CreateAutoScalingGroup(ctx context.Context, g StoredAutoScalingGroup) error {
	subnetsJSON, err := encodeStringSlice(g.SubnetIDs)
	if err != nil {
		return err
	}
	azJSON, err := encodeStringSlice(g.AvailabilityZones)
	if err != nil {
		return err
	}
	instJSON, err := encodeStringSlice(g.InstanceIDs)
	if err != nil {
		return err
	}
	metricsJSON, err := encodeStringSlice(g.EnabledMetrics)
	if err != nil {
		return err
	}
	tagsJSON, err := encodeTags(g.Tags)
	if err != nil {
		return err
	}
	if g.HealthCheckType == "" {
		g.HealthCheckType = "EC2"
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO ec2_autoscaling_groups (`+asgSelectCols+`)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		g.AutoScalingGroupName, g.MinSize, g.MaxSize, g.DesiredCapacity,
		g.LaunchTemplateID, g.LaunchTemplateName, g.LaunchTemplateVersion, g.VPCZoneIdentifier,
		subnetsJSON, azJSON, instJSON, g.HealthCheckType,
		g.HealthCheckGracePeriod, g.DefaultCooldown, metricsJSON, tagsJSON, g.CreatedAt,
	)
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return ErrAutoScalingGroupAlreadyExists
	}
	return err
}

// GetAutoScalingGroup loads one group by name.
func (s *SQLiteStore) GetAutoScalingGroup(ctx context.Context, name string) (*StoredAutoScalingGroup, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrEC2InvalidParameter
	}
	row := s.db.QueryRowContext(ctx, `SELECT `+asgSelectCols+` FROM ec2_autoscaling_groups WHERE auto_scaling_group_name = ?`, name)
	g, err := scanASG(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrAutoScalingGroupNotFound
	}
	return g, err
}

// ListAutoScalingGroups lists groups, optionally filtered by name.
func (s *SQLiteStore) ListAutoScalingGroups(ctx context.Context, names []string) ([]StoredAutoScalingGroup, error) {
	q := `SELECT ` + asgSelectCols + ` FROM ec2_autoscaling_groups`
	var args []any
	if len(names) > 0 {
		placeholders := strings.Repeat("?,", len(names))
		placeholders = placeholders[:len(placeholders)-1]
		q += " WHERE auto_scaling_group_name IN (" + placeholders + ")"
		for _, n := range names {
			args = append(args, n)
		}
	}
	q += " ORDER BY created_at"
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredAutoScalingGroup
	for rows.Next() {
		g, err := scanASG(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

// UpdateAutoScalingGroup replaces mutable fields on an existing group.
func (s *SQLiteStore) UpdateAutoScalingGroup(ctx context.Context, g StoredAutoScalingGroup) error {
	subnetsJSON, err := encodeStringSlice(g.SubnetIDs)
	if err != nil {
		return err
	}
	azJSON, err := encodeStringSlice(g.AvailabilityZones)
	if err != nil {
		return err
	}
	instJSON, err := encodeStringSlice(g.InstanceIDs)
	if err != nil {
		return err
	}
	metricsJSON, err := encodeStringSlice(g.EnabledMetrics)
	if err != nil {
		return err
	}
	tagsJSON, err := encodeTags(g.Tags)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE ec2_autoscaling_groups SET
	min_size = ?, max_size = ?, desired_capacity = ?,
	launch_template_id = ?, launch_template_name = ?, launch_template_version = ?,
	vpc_zone_identifier = ?, subnet_ids_json = ?, availability_zones_json = ?,
	instance_ids_json = ?, health_check_type = ?, health_check_grace_period = ?,
	default_cooldown = ?, enabled_metrics_json = ?, tags_json = ?
WHERE auto_scaling_group_name = ?`,
		g.MinSize, g.MaxSize, g.DesiredCapacity,
		g.LaunchTemplateID, g.LaunchTemplateName, g.LaunchTemplateVersion,
		g.VPCZoneIdentifier, subnetsJSON, azJSON,
		instJSON, g.HealthCheckType, g.HealthCheckGracePeriod,
		g.DefaultCooldown, metricsJSON, tagsJSON, g.AutoScalingGroupName,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrAutoScalingGroupNotFound
	}
	return nil
}

// DeleteAutoScalingGroup removes a group by name.
func (s *SQLiteStore) DeleteAutoScalingGroup(ctx context.Context, name string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ec2_autoscaling_groups WHERE auto_scaling_group_name = ?`, strings.TrimSpace(name))
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrAutoScalingGroupNotFound
	}
	return nil
}

// SetAutoScalingGroupInstances updates tracked instance IDs for a group.
func (s *SQLiteStore) SetAutoScalingGroupInstances(ctx context.Context, name string, instanceIDs []string) error {
	instJSON, err := encodeStringSlice(instanceIDs)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE ec2_autoscaling_groups SET instance_ids_json = ? WHERE auto_scaling_group_name = ?`, instJSON, name)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrAutoScalingGroupNotFound
	}
	return nil
}