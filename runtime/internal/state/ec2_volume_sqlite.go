package state

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

const ec2VolumeSelectCols = `volume_id, size_gib, availability_zone, volume_type, state,
	snapshot_id, encrypted, instance_id, device_name, tags_json, created_at`

func scanEC2Volume(row scanner) (*StoredEC2Volume, error) {
	var vol StoredEC2Volume
	var enc int
	var tagsJSON string
	if err := row.Scan(
		&vol.VolumeID, &vol.SizeGiB, &vol.AvailabilityZone, &vol.VolumeType, &vol.State,
		&vol.SnapshotID, &enc, &vol.InstanceID, &vol.DeviceName, &tagsJSON, &vol.CreatedAt,
	); err != nil {
		return nil, err
	}
	vol.Encrypted = enc != 0
	var err error
	vol.Tags, err = decodeTags(tagsJSON)
	if err != nil {
		return nil, err
	}
	return &vol, nil
}

// CreateEC2Volume inserts a metadata EBS volume row.
func (s *SQLiteStore) CreateEC2Volume(ctx context.Context, vol StoredEC2Volume) error {
	tagsJSON, err := encodeTags(vol.Tags)
	if err != nil {
		return err
	}
	if vol.State == "" {
		vol.State = "available"
	}
	enc := 0
	if vol.Encrypted {
		enc = 1
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO ec2_volumes (
	volume_id, size_gib, availability_zone, volume_type, state,
	snapshot_id, encrypted, instance_id, device_name, tags_json, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		vol.VolumeID, vol.SizeGiB, vol.AvailabilityZone, vol.VolumeType, vol.State,
		vol.SnapshotID, enc, vol.InstanceID, vol.DeviceName, tagsJSON, vol.CreatedAt,
	)
	return err
}

// GetEC2Volume loads one volume by id.
func (s *SQLiteStore) GetEC2Volume(ctx context.Context, volumeID string) (*StoredEC2Volume, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+ec2VolumeSelectCols+` FROM ec2_volumes WHERE volume_id = ?`, volumeID)
	vol, err := scanEC2Volume(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEC2VolumeNotFound
		}
		return nil, err
	}
	return vol, nil
}

// ListEC2Volumes returns volumes matching optional filters.
func (s *SQLiteStore) ListEC2Volumes(ctx context.Context, volumeIDs []string) ([]StoredEC2Volume, error) {
	q := `SELECT ` + ec2VolumeSelectCols + ` FROM ec2_volumes`
	var args []any
	if len(volumeIDs) > 0 {
		q += " WHERE volume_id IN (" + sqlPlaceholders(len(volumeIDs)) + ")"
		for _, id := range volumeIDs {
			args = append(args, id)
		}
	}
	q += " ORDER BY created_at, volume_id"
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEC2Volume
	for rows.Next() {
		vol, err := scanEC2Volume(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *vol)
	}
	return out, rows.Err()
}

// DeleteEC2Volume removes a volume row.
func (s *SQLiteStore) DeleteEC2Volume(ctx context.Context, volumeID string) error {
	if strings.TrimSpace(volumeID) == "" {
		return ErrEC2InvalidParameter
	}
	vol, err := s.GetEC2Volume(ctx, volumeID)
	if err != nil {
		return err
	}
	if vol.InstanceID != "" {
		return ErrEC2VolumeInUse
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM ec2_volumes WHERE volume_id = ?`, volumeID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrEC2VolumeNotFound
	}
	return nil
}

// AttachEC2Volume links a volume to an instance (metadata only).
func (s *SQLiteStore) AttachEC2Volume(ctx context.Context, volumeID, instanceID, deviceName string) (*StoredEC2Volume, error) {
	volumeID = strings.TrimSpace(volumeID)
	instanceID = strings.TrimSpace(instanceID)
	if volumeID == "" || instanceID == "" {
		return nil, ErrEC2InvalidParameter
	}
	vol, err := s.GetEC2Volume(ctx, volumeID)
	if err != nil {
		return nil, err
	}
	if vol.InstanceID != "" {
		return nil, ErrEC2VolumeAlreadyAttached
	}
	if _, err := s.GetEC2Instance(ctx, instanceID); err != nil {
		return nil, err
	}
	if deviceName == "" {
		deviceName = "/dev/sdf"
	}
	_, err = s.db.ExecContext(ctx, `
UPDATE ec2_volumes SET instance_id = ?, device_name = ?, state = 'in-use'
WHERE volume_id = ?`,
		instanceID, deviceName, volumeID,
	)
	if err != nil {
		return nil, err
	}
	return s.GetEC2Volume(ctx, volumeID)
}

// DetachEC2Volume clears volume attachment metadata.
func (s *SQLiteStore) DetachEC2Volume(ctx context.Context, volumeID, instanceID string) (*StoredEC2Volume, error) {
	volumeID = strings.TrimSpace(volumeID)
	if volumeID == "" {
		return nil, ErrEC2InvalidParameter
	}
	vol, err := s.GetEC2Volume(ctx, volumeID)
	if err != nil {
		return nil, err
	}
	if vol.InstanceID == "" {
		return nil, ErrEC2VolumeNotAttached
	}
	instanceID = strings.TrimSpace(instanceID)
	if instanceID != "" && instanceID != vol.InstanceID {
		return nil, ErrEC2VolumeNotAttached
	}
	_, err = s.db.ExecContext(ctx, `
UPDATE ec2_volumes SET instance_id = '', device_name = '', state = 'available'
WHERE volume_id = ?`, volumeID)
	if err != nil {
		return nil, err
	}
	return s.GetEC2Volume(ctx, volumeID)
}
