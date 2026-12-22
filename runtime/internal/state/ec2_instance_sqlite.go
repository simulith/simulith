package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

const ec2InstanceSelectCols = `instance_id, reservation_id, image_id, instance_type, state,
	subnet_id, vpc_id, security_group_ids_json, private_ip_address, public_ip_address, availability_zone,
	key_name, sidecar_container, ssh_host_port, tags_json, created_at`

func scanEC2Instance(row scanner) (*StoredEC2Instance, error) {
	var inst StoredEC2Instance
	var sgJSON, tagsJSON string
	if err := row.Scan(
		&inst.InstanceID, &inst.ReservationID, &inst.ImageID, &inst.InstanceType, &inst.State,
		&inst.SubnetID, &inst.VPCID, &sgJSON, &inst.PrivateIPAddress, &inst.PublicIPAddress, &inst.AvailabilityZone,
		&inst.KeyName, &inst.SidecarContainer, &inst.SSHHostPort, &tagsJSON, &inst.CreatedAt,
	); err != nil {
		return nil, err
	}
	var err error
	inst.SecurityGroupIDs, err = decodeStringSlice(sgJSON)
	if err != nil {
		return nil, err
	}
	inst.Tags, err = decodeTags(tagsJSON)
	if err != nil {
		return nil, err
	}
	return &inst, nil
}

// CreateEC2Instance inserts a metadata EC2 instance row.
func (s *SQLiteStore) CreateEC2Instance(ctx context.Context, inst StoredEC2Instance) error {
	sgJSON, err := encodeStringSlice(inst.SecurityGroupIDs)
	if err != nil {
		return err
	}
	tagsJSON, err := encodeTags(inst.Tags)
	if err != nil {
		return err
	}
	if inst.State == "" {
		inst.State = "running"
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO ec2_instances (
	instance_id, reservation_id, image_id, instance_type, state,
	subnet_id, vpc_id, security_group_ids_json, private_ip_address, public_ip_address, availability_zone,
	key_name, sidecar_container, ssh_host_port, tags_json, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		inst.InstanceID, inst.ReservationID, inst.ImageID, inst.InstanceType, inst.State,
		inst.SubnetID, inst.VPCID, sgJSON, inst.PrivateIPAddress, inst.PublicIPAddress, inst.AvailabilityZone,
		inst.KeyName, inst.SidecarContainer, inst.SSHHostPort, tagsJSON, inst.CreatedAt,
	)
	return err
}

// GetEC2Instance loads one instance by id.
func (s *SQLiteStore) GetEC2Instance(ctx context.Context, instanceID string) (*StoredEC2Instance, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+ec2InstanceSelectCols+` FROM ec2_instances WHERE instance_id = ?`, instanceID)
	inst, err := scanEC2Instance(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEC2InstanceNotFound
		}
		return nil, err
	}
	return inst, nil
}

// ListEC2Instances returns instances matching optional id / subnet / vpc filters.
func (s *SQLiteStore) ListEC2Instances(ctx context.Context, instanceIDs, subnetIDs, vpcIDs []string) ([]StoredEC2Instance, error) {
	q := `SELECT ` + ec2InstanceSelectCols + ` FROM ec2_instances`
	var args []any
	var where []string
	if len(instanceIDs) > 0 {
		where = append(where, "instance_id IN ("+sqlPlaceholders(len(instanceIDs))+")")
		for _, id := range instanceIDs {
			args = append(args, id)
		}
	}
	if len(subnetIDs) > 0 {
		where = append(where, "subnet_id IN ("+sqlPlaceholders(len(subnetIDs))+")")
		for _, id := range subnetIDs {
			args = append(args, id)
		}
	}
	if len(vpcIDs) > 0 {
		where = append(where, "vpc_id IN ("+sqlPlaceholders(len(vpcIDs))+")")
		for _, id := range vpcIDs {
			args = append(args, id)
		}
	}
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY created_at, instance_id"
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEC2Instance
	for rows.Next() {
		inst, err := scanEC2Instance(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *inst)
	}
	return out, rows.Err()
}

// DeleteEC2Instances removes instances and returns the rows that were deleted.
func (s *SQLiteStore) DeleteEC2Instances(ctx context.Context, instanceIDs []string) ([]StoredEC2Instance, error) {
	if len(instanceIDs) == 0 {
		return nil, ErrEC2InvalidParameter
	}
	existing, err := s.ListEC2Instances(ctx, instanceIDs, nil, nil)
	if err != nil {
		return nil, err
	}
	if len(existing) != len(instanceIDs) {
		return nil, ErrEC2InstanceNotFound
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	for _, id := range instanceIDs {
		res, err := tx.ExecContext(ctx, `DELETE FROM ec2_instances WHERE instance_id = ?`, id)
		if err != nil {
			return nil, err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return nil, ErrEC2InstanceNotFound
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return existing, nil
}

func sqlPlaceholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimRight(strings.Repeat("?,", n), ",")
}
