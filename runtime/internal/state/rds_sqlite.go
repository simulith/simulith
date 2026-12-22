package state

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

func encodeStringList(items []string) (string, error) {
	if items == nil {
		items = []string{}
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]", err
	}
	return string(b), nil
}

func decodeStringList(raw string) ([]string, error) {
	if raw == "" || raw == "[]" {
		return []string{}, nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func encodeParameters(items []StoredRDSParameter) (string, error) {
	if items == nil {
		items = []StoredRDSParameter{}
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]", err
	}
	return string(b), nil
}

func decodeParameters(raw string) ([]StoredRDSParameter, error) {
	if raw == "" || raw == "[]" {
		return []StoredRDSParameter{}, nil
	}
	var out []StoredRDSParameter
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return out, nil
}

type rdsInstanceSettingsJSON struct {
	MaxAllocatedStorage          int      `json:"MaxAllocatedStorage"`
	BackupRetentionPeriod        int      `json:"BackupRetentionPeriod"`
	PreferredBackupWindow        string   `json:"PreferredBackupWindow"`
	PreferredMaintenanceWindow   string   `json:"PreferredMaintenanceWindow"`
	CopyTagsToSnapshot           bool     `json:"CopyTagsToSnapshot"`
	AutoMinorVersionUpgrade      bool     `json:"AutoMinorVersionUpgrade"`
	AllowMajorVersionUpgrade     bool     `json:"AllowMajorVersionUpgrade"`
	DeletionProtection           bool     `json:"DeletionProtection"`
	MonitoringInterval           int      `json:"MonitoringInterval"`
	EnabledCloudwatchLogsExports []string `json:"EnabledCloudwatchLogsExports"`
	PerformanceInsightsEnabled   bool     `json:"PerformanceInsightsEnabled"`
}

func encodeInstanceSettings(inst StoredRDSInstance) (string, error) {
	logs := inst.EnabledCloudwatchLogsExports
	if logs == nil {
		logs = []string{}
	}
	b, err := json.Marshal(rdsInstanceSettingsJSON{
		MaxAllocatedStorage:          inst.MaxAllocatedStorage,
		BackupRetentionPeriod:        inst.BackupRetentionPeriod,
		PreferredBackupWindow:        inst.PreferredBackupWindow,
		PreferredMaintenanceWindow:   inst.PreferredMaintenanceWindow,
		CopyTagsToSnapshot:           inst.CopyTagsToSnapshot,
		AutoMinorVersionUpgrade:      inst.AutoMinorVersionUpgrade,
		AllowMajorVersionUpgrade:     inst.AllowMajorVersionUpgrade,
		DeletionProtection:           inst.DeletionProtection,
		MonitoringInterval:           inst.MonitoringInterval,
		EnabledCloudwatchLogsExports: logs,
		PerformanceInsightsEnabled:   inst.PerformanceInsightsEnabled,
	})
	if err != nil {
		return "{}", err
	}
	return string(b), nil
}

func applyInstanceSettingsJSON(inst *StoredRDSInstance, raw string) error {
	if raw == "" || raw == "{}" {
		return nil
	}
	var s rdsInstanceSettingsJSON
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return err
	}
	inst.MaxAllocatedStorage = s.MaxAllocatedStorage
	inst.BackupRetentionPeriod = s.BackupRetentionPeriod
	inst.PreferredBackupWindow = s.PreferredBackupWindow
	inst.PreferredMaintenanceWindow = s.PreferredMaintenanceWindow
	inst.CopyTagsToSnapshot = s.CopyTagsToSnapshot
	inst.AutoMinorVersionUpgrade = s.AutoMinorVersionUpgrade
	inst.AllowMajorVersionUpgrade = s.AllowMajorVersionUpgrade
	inst.DeletionProtection = s.DeletionProtection
	inst.MonitoringInterval = s.MonitoringInterval
	inst.EnabledCloudwatchLogsExports = s.EnabledCloudwatchLogsExports
	if inst.EnabledCloudwatchLogsExports == nil {
		inst.EnabledCloudwatchLogsExports = []string{}
	}
	inst.PerformanceInsightsEnabled = s.PerformanceInsightsEnabled
	return nil
}

// CreateSubnetGroup inserts a DB subnet group.
func (s *SQLiteStore) CreateSubnetGroup(ctx context.Context, g StoredRDSSubnetGroup) error {
	subnetsJSON, err := encodeStringList(g.SubnetIDs)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO rds_db_subnet_groups (name, description, subnet_ids_json, arn, created_at)
VALUES (?, ?, ?, ?, ?)`,
		g.Name, g.Description, subnetsJSON, g.ARN, g.CreatedAt,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrRDSSubnetGroupExists
	}
	return err
}

func scanSubnetGroup(row scanner) (*StoredRDSSubnetGroup, error) {
	var g StoredRDSSubnetGroup
	var subnetsJSON string
	if err := row.Scan(&g.Name, &g.Description, &subnetsJSON, &g.ARN, &g.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrRDSSubnetGroupNotFound
		}
		return nil, err
	}
	subnets, err := decodeStringList(subnetsJSON)
	if err != nil {
		return nil, err
	}
	g.SubnetIDs = subnets
	return &g, nil
}

// GetSubnetGroup loads a subnet group by name.
func (s *SQLiteStore) GetSubnetGroup(ctx context.Context, name string) (*StoredRDSSubnetGroup, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT name, description, subnet_ids_json, arn, created_at FROM rds_db_subnet_groups WHERE name = ?`, name)
	return scanSubnetGroup(row)
}

// ListSubnetGroups returns subnet groups optionally filtered by name.
func (s *SQLiteStore) ListSubnetGroups(ctx context.Context, names []string) ([]StoredRDSSubnetGroup, error) {
	query := `SELECT name, description, subnet_ids_json, arn, created_at FROM rds_db_subnet_groups`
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
	var out []StoredRDSSubnetGroup
	for rows.Next() {
		g, err := scanSubnetGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

// UpdateSubnetGroup updates description and/or subnet membership.
func (s *SQLiteStore) UpdateSubnetGroup(ctx context.Context, name string, description string, subnetIDs []string, updateDescription, updateSubnets bool) error {
	group, err := s.GetSubnetGroup(ctx, name)
	if err != nil {
		return err
	}
	if updateDescription {
		group.Description = description
	}
	if updateSubnets {
		group.SubnetIDs = subnetIDs
	}
	subnetsJSON, err := encodeStringList(group.SubnetIDs)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE rds_db_subnet_groups SET description = ?, subnet_ids_json = ? WHERE name = ?`,
		group.Description, subnetsJSON, name,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRDSSubnetGroupNotFound
	}
	return nil
}

// DeleteSubnetGroup removes a subnet group when unused.
func (s *SQLiteStore) DeleteSubnetGroup(ctx context.Context, name string) error {
	var used int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM rds_db_instances WHERE subnet_group_name = ?`, name).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return errors.New("subnet group in use")
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM rds_db_subnet_groups WHERE name = ?`, name)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRDSSubnetGroupNotFound
	}
	return nil
}

// CreateParameterGroup inserts a DB parameter group.
func (s *SQLiteStore) CreateParameterGroup(ctx context.Context, g StoredRDSParameterGroup) error {
	paramsJSON, err := encodeParameters(g.Parameters)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO rds_db_parameter_groups (name, family, description, arn, created_at, parameters_json)
VALUES (?, ?, ?, ?, ?, ?)`,
		g.Name, g.Family, g.Description, g.ARN, g.CreatedAt, paramsJSON,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrRDSParameterGroupExists
	}
	return err
}

func scanParameterGroup(row scanner) (*StoredRDSParameterGroup, error) {
	var g StoredRDSParameterGroup
	var paramsJSON string
	if err := row.Scan(&g.Name, &g.Family, &g.Description, &g.ARN, &g.CreatedAt, &paramsJSON); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrRDSParameterGroupNotFound
		}
		return nil, err
	}
	params, err := decodeParameters(paramsJSON)
	if err != nil {
		return nil, err
	}
	g.Parameters = params
	return &g, nil
}

// GetParameterGroup loads a parameter group.
func (s *SQLiteStore) GetParameterGroup(ctx context.Context, name string) (*StoredRDSParameterGroup, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT name, family, description, arn, created_at, parameters_json FROM rds_db_parameter_groups WHERE name = ?`, name)
	return scanParameterGroup(row)
}

// ListParameterGroups returns parameter groups.
func (s *SQLiteStore) ListParameterGroups(ctx context.Context, names []string) ([]StoredRDSParameterGroup, error) {
	query := `SELECT name, family, description, arn, created_at, parameters_json FROM rds_db_parameter_groups`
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
	var out []StoredRDSParameterGroup
	for rows.Next() {
		g, err := scanParameterGroup(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

// UpdateParameterGroupParameters replaces stored user parameters for a group.
func (s *SQLiteStore) UpdateParameterGroupParameters(ctx context.Context, name string, params []StoredRDSParameter) error {
	paramsJSON, err := encodeParameters(params)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE rds_db_parameter_groups SET parameters_json = ? WHERE name = ?`, paramsJSON, name)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRDSParameterGroupNotFound
	}
	return nil
}

// DeleteParameterGroup removes a parameter group.
func (s *SQLiteStore) DeleteParameterGroup(ctx context.Context, name string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM rds_db_parameter_groups WHERE name = ?`, name)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRDSParameterGroupNotFound
	}
	return nil
}

// CreateInstance inserts a DB instance record.
func (s *SQLiteStore) CreateInstance(ctx context.Context, inst StoredRDSInstance) error {
	sgJSON, err := encodeStringList(inst.VpcSecurityGroupIDs)
	if err != nil {
		return err
	}
	settingsJSON, err := encodeInstanceSettings(inst)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO rds_db_instances (
  identifier, resource_id, arn, engine, engine_version, instance_class, allocated_storage,
  storage_type, storage_encrypted, db_name, master_username, master_password, port,
  subnet_group_name, vpc_security_group_ids_json, parameter_group_name, publicly_accessible,
  status, endpoint_address, endpoint_port, container_name, host_port, skip_final_snapshot, created_at, settings_json
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		inst.Identifier, inst.ResourceID, inst.ARN, inst.Engine, inst.EngineVersion, inst.InstanceClass,
		inst.AllocatedStorage, inst.StorageType, boolToInt(inst.StorageEncrypted), inst.DBName,
		inst.MasterUsername, inst.MasterPassword, inst.Port, inst.SubnetGroupName, sgJSON,
		inst.ParameterGroupName, boolToInt(inst.PubliclyAccessible), inst.Status, inst.EndpointAddress,
		inst.EndpointPort, inst.ContainerName, inst.HostPort, boolToInt(inst.SkipFinalSnapshot), inst.CreatedAt, settingsJSON,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrRDSInstanceAlreadyExists
	}
	return err
}

func scanInstance(row scanner) (*StoredRDSInstance, error) {
	var inst StoredRDSInstance
	var encrypted, public, skipFinal int
	var sgJSON, settingsJSON string
	if err := row.Scan(
		&inst.Identifier, &inst.ResourceID, &inst.ARN, &inst.Engine, &inst.EngineVersion,
		&inst.InstanceClass, &inst.AllocatedStorage, &inst.StorageType, &encrypted, &inst.DBName,
		&inst.MasterUsername, &inst.MasterPassword, &inst.Port, &inst.SubnetGroupName, &sgJSON,
		&inst.ParameterGroupName, &public, &inst.Status, &inst.EndpointAddress, &inst.EndpointPort,
		&inst.ContainerName, &inst.HostPort, &skipFinal, &inst.CreatedAt, &settingsJSON,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrRDSInstanceNotFound
		}
		return nil, err
	}
	inst.StorageEncrypted = encrypted != 0
	inst.PubliclyAccessible = public != 0
	inst.SkipFinalSnapshot = skipFinal != 0
	sgs, err := decodeStringList(sgJSON)
	if err != nil {
		return nil, err
	}
	inst.VpcSecurityGroupIDs = sgs
	if err := applyInstanceSettingsJSON(&inst, settingsJSON); err != nil {
		return nil, err
	}
	return &inst, nil
}

// GetInstance loads a DB instance by identifier.
func (s *SQLiteStore) GetInstance(ctx context.Context, identifier string) (*StoredRDSInstance, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT identifier, resource_id, arn, engine, engine_version, instance_class, allocated_storage,
  storage_type, storage_encrypted, db_name, master_username, master_password, port,
  subnet_group_name, vpc_security_group_ids_json, parameter_group_name, publicly_accessible,
  status, endpoint_address, endpoint_port, container_name, host_port, skip_final_snapshot, created_at, settings_json
FROM rds_db_instances WHERE identifier = ?`, identifier)
	return scanInstance(row)
}

// ListInstances returns DB instances optionally filtered.
func (s *SQLiteStore) ListInstances(ctx context.Context, identifiers []string) ([]StoredRDSInstance, error) {
	query := `
SELECT identifier, resource_id, arn, engine, engine_version, instance_class, allocated_storage,
  storage_type, storage_encrypted, db_name, master_username, master_password, port,
  subnet_group_name, vpc_security_group_ids_json, parameter_group_name, publicly_accessible,
  status, endpoint_address, endpoint_port, container_name, host_port, skip_final_snapshot, created_at, settings_json
FROM rds_db_instances`
	var args []any
	if len(identifiers) > 0 {
		ph := make([]string, len(identifiers))
		for i, id := range identifiers {
			ph[i] = "?"
			args = append(args, id)
		}
		query += " WHERE identifier IN (" + strings.Join(ph, ",") + ")"
	}
	query += " ORDER BY identifier"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredRDSInstance
	for rows.Next() {
		inst, err := scanInstance(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *inst)
	}
	return out, rows.Err()
}

// UpdateInstance replaces a DB instance record (settings and mutable fields).
func (s *SQLiteStore) UpdateInstance(ctx context.Context, inst StoredRDSInstance) error {
	sgJSON, err := encodeStringList(inst.VpcSecurityGroupIDs)
	if err != nil {
		return err
	}
	settingsJSON, err := encodeInstanceSettings(inst)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE rds_db_instances SET
  engine_version = ?, instance_class = ?, allocated_storage = ?, storage_type = ?,
  vpc_security_group_ids_json = ?, parameter_group_name = ?, publicly_accessible = ?,
  skip_final_snapshot = ?, settings_json = ?
WHERE identifier = ?`,
		inst.EngineVersion, inst.InstanceClass, inst.AllocatedStorage, inst.StorageType,
		sgJSON, inst.ParameterGroupName, boolToInt(inst.PubliclyAccessible),
		boolToInt(inst.SkipFinalSnapshot), settingsJSON, inst.Identifier,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRDSInstanceNotFound
	}
	return nil
}

// DeleteInstance removes a DB instance record.
func (s *SQLiteStore) DeleteInstance(ctx context.Context, identifier string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM rds_db_instances WHERE identifier = ?`, identifier)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRDSInstanceNotFound
	}
	return nil
}

type rdsProxySettingsJSON struct {
	IdleClientTimeout    int                      `json:"IdleClientTimeout"`
	DebugLogging         bool                     `json:"DebugLogging"`
	ConnectionPoolConfig rdsProxyPoolSettingsJSON `json:"ConnectionPoolConfig"`
}

type rdsProxyPoolSettingsJSON struct {
	MaxConnectionsPercent     int      `json:"MaxConnectionsPercent"`
	MaxIdleConnectionsPercent int      `json:"MaxIdleConnectionsPercent"`
	ConnectionBorrowTimeout   int      `json:"ConnectionBorrowTimeout"`
	InitQuery                 string   `json:"InitQuery"`
	SessionPinningFilters     []string `json:"SessionPinningFilters"`
}

func defaultProxyPoolConfig() StoredRDSProxyPoolConfig {
	return StoredRDSProxyPoolConfig{
		MaxConnectionsPercent:     100,
		MaxIdleConnectionsPercent: 50,
		ConnectionBorrowTimeout:   120,
		SessionPinningFilters:     []string{},
	}
}

func encodeProxySettings(proxy StoredRDSProxy) (string, error) {
	pool := proxy.ConnectionPoolConfig
	if pool.SessionPinningFilters == nil {
		pool.SessionPinningFilters = []string{}
	}
	b, err := json.Marshal(rdsProxySettingsJSON{
		IdleClientTimeout: proxy.IdleClientTimeout,
		DebugLogging:      proxy.DebugLogging,
		ConnectionPoolConfig: rdsProxyPoolSettingsJSON{
			MaxConnectionsPercent:     pool.MaxConnectionsPercent,
			MaxIdleConnectionsPercent: pool.MaxIdleConnectionsPercent,
			ConnectionBorrowTimeout:   pool.ConnectionBorrowTimeout,
			InitQuery:                 pool.InitQuery,
			SessionPinningFilters:     pool.SessionPinningFilters,
		},
	})
	if err != nil {
		return "{}", err
	}
	return string(b), nil
}

func applyProxySettingsJSON(proxy *StoredRDSProxy, raw string) error {
	if raw == "" || raw == "{}" {
		if proxy.IdleClientTimeout == 0 {
			proxy.IdleClientTimeout = 1800
		}
		if proxy.ConnectionPoolConfig.MaxConnectionsPercent == 0 {
			proxy.ConnectionPoolConfig = defaultProxyPoolConfig()
		}
		return nil
	}
	var s rdsProxySettingsJSON
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return err
	}
	proxy.IdleClientTimeout = s.IdleClientTimeout
	proxy.DebugLogging = s.DebugLogging
	filters := s.ConnectionPoolConfig.SessionPinningFilters
	if filters == nil {
		filters = []string{}
	}
	proxy.ConnectionPoolConfig = StoredRDSProxyPoolConfig{
		MaxConnectionsPercent:     s.ConnectionPoolConfig.MaxConnectionsPercent,
		MaxIdleConnectionsPercent: s.ConnectionPoolConfig.MaxIdleConnectionsPercent,
		ConnectionBorrowTimeout:   s.ConnectionPoolConfig.ConnectionBorrowTimeout,
		InitQuery:                 s.ConnectionPoolConfig.InitQuery,
		SessionPinningFilters:     filters,
	}
	if proxy.IdleClientTimeout == 0 {
		proxy.IdleClientTimeout = 1800
	}
	if proxy.ConnectionPoolConfig.MaxConnectionsPercent == 0 {
		proxy.ConnectionPoolConfig = defaultProxyPoolConfig()
	}
	return nil
}

func encodeProxyAuths(auths []StoredRDSProxyAuth) (string, error) {
	if auths == nil {
		auths = []StoredRDSProxyAuth{}
	}
	b, err := json.Marshal(auths)
	if err != nil {
		return "[]", err
	}
	return string(b), nil
}

func decodeProxyAuths(raw string) ([]StoredRDSProxyAuth, error) {
	if raw == "" || raw == "[]" {
		return []StoredRDSProxyAuth{}, nil
	}
	var out []StoredRDSProxyAuth
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return out, nil
}

// CreateProxy inserts an RDS Proxy record.
func (s *SQLiteStore) CreateProxy(ctx context.Context, proxy StoredRDSProxy) error {
	subnetsJSON, err := encodeStringList(proxy.VpcSubnetIDs)
	if err != nil {
		return err
	}
	sgsJSON, err := encodeStringList(proxy.VpcSecurityGroupIDs)
	if err != nil {
		return err
	}
	authsJSON, err := encodeProxyAuths(proxy.Auths)
	if err != nil {
		return err
	}
	settingsJSON, err := encodeProxySettings(proxy)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO rds_db_proxies (
  name, arn, engine_family, role_arn, vpc_subnet_ids_json, vpc_security_group_ids_json,
  require_tls, auths_json, status, endpoint_address, endpoint_port, target_group_name, created_at, settings_json
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		proxy.Name, proxy.ARN, proxy.EngineFamily, proxy.RoleArn, subnetsJSON, sgsJSON,
		boolToInt(proxy.RequireTLS), authsJSON, proxy.Status, proxy.EndpointAddress,
		proxy.EndpointPort, proxy.TargetGroupName, proxy.CreatedAt, settingsJSON,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrRDSProxyAlreadyExists
	}
	return err
}

func scanProxy(row scanner) (*StoredRDSProxy, error) {
	var proxy StoredRDSProxy
	var requireTLS int
	var subnetsJSON, sgsJSON, authsJSON, settingsJSON string
	if err := row.Scan(
		&proxy.Name, &proxy.ARN, &proxy.EngineFamily, &proxy.RoleArn, &subnetsJSON, &sgsJSON,
		&requireTLS, &authsJSON, &proxy.Status, &proxy.EndpointAddress, &proxy.EndpointPort,
		&proxy.TargetGroupName, &proxy.CreatedAt, &settingsJSON,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrRDSProxyNotFound
		}
		return nil, err
	}
	proxy.RequireTLS = requireTLS != 0
	subnets, err := decodeStringList(subnetsJSON)
	if err != nil {
		return nil, err
	}
	proxy.VpcSubnetIDs = subnets
	sgs, err := decodeStringList(sgsJSON)
	if err != nil {
		return nil, err
	}
	proxy.VpcSecurityGroupIDs = sgs
	auths, err := decodeProxyAuths(authsJSON)
	if err != nil {
		return nil, err
	}
	proxy.Auths = auths
	if err := applyProxySettingsJSON(&proxy, settingsJSON); err != nil {
		return nil, err
	}
	return &proxy, nil
}

// GetProxy loads a proxy by name.
func (s *SQLiteStore) GetProxy(ctx context.Context, name string) (*StoredRDSProxy, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT name, arn, engine_family, role_arn, vpc_subnet_ids_json, vpc_security_group_ids_json,
  require_tls, auths_json, status, endpoint_address, endpoint_port, target_group_name, created_at, settings_json
FROM rds_db_proxies WHERE name = ?`, name)
	return scanProxy(row)
}

// ListProxies returns proxies optionally filtered by name.
func (s *SQLiteStore) ListProxies(ctx context.Context, names []string) ([]StoredRDSProxy, error) {
	query := `
SELECT name, arn, engine_family, role_arn, vpc_subnet_ids_json, vpc_security_group_ids_json,
  require_tls, auths_json, status, endpoint_address, endpoint_port, target_group_name, created_at, settings_json
FROM rds_db_proxies`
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
	var out []StoredRDSProxy
	for rows.Next() {
		proxy, err := scanProxy(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *proxy)
	}
	return out, rows.Err()
}

// UpdateProxy replaces mutable proxy fields.
func (s *SQLiteStore) UpdateProxy(ctx context.Context, proxy StoredRDSProxy) error {
	subnetsJSON, err := encodeStringList(proxy.VpcSubnetIDs)
	if err != nil {
		return err
	}
	sgsJSON, err := encodeStringList(proxy.VpcSecurityGroupIDs)
	if err != nil {
		return err
	}
	authsJSON, err := encodeProxyAuths(proxy.Auths)
	if err != nil {
		return err
	}
	settingsJSON, err := encodeProxySettings(proxy)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE rds_db_proxies SET
  arn = ?, engine_family = ?, role_arn = ?, vpc_subnet_ids_json = ?, vpc_security_group_ids_json = ?,
  require_tls = ?, auths_json = ?, status = ?, endpoint_address = ?, endpoint_port = ?,
  target_group_name = ?, created_at = ?, settings_json = ?
WHERE name = ?`,
		proxy.ARN, proxy.EngineFamily, proxy.RoleArn, subnetsJSON, sgsJSON,
		boolToInt(proxy.RequireTLS), authsJSON, proxy.Status, proxy.EndpointAddress,
		proxy.EndpointPort, proxy.TargetGroupName, proxy.CreatedAt, settingsJSON, proxy.Name,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRDSProxyNotFound
	}
	return nil
}

// DeleteProxy removes a proxy record.
func (s *SQLiteStore) DeleteProxy(ctx context.Context, name string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM rds_db_proxy_targets WHERE proxy_name = ?`, name); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM rds_db_proxies WHERE name = ?`, name)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRDSProxyNotFound
	}
	return nil
}

// RegisterProxyTarget inserts a proxy target row.
func (s *SQLiteStore) RegisterProxyTarget(ctx context.Context, target StoredRDSProxyTarget) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO rds_db_proxy_targets (
  proxy_name, target_group_name, db_instance_identifier, port, target_type, registered_at
) VALUES (?, ?, ?, ?, ?, ?)`,
		target.ProxyName, target.TargetGroupName, target.DBInstanceIdentifier,
		target.Port, target.TargetType, target.RegisteredAt,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return ErrRDSProxyTargetExists
	}
	return err
}

func scanProxyTarget(row scanner) (*StoredRDSProxyTarget, error) {
	var target StoredRDSProxyTarget
	if err := row.Scan(
		&target.ProxyName, &target.TargetGroupName, &target.DBInstanceIdentifier,
		&target.Port, &target.TargetType, &target.RegisteredAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrRDSProxyTargetNotFound
		}
		return nil, err
	}
	return &target, nil
}

// ListProxyTargets returns targets for a proxy and optional target group.
func (s *SQLiteStore) ListProxyTargets(ctx context.Context, proxyName, targetGroupName string) ([]StoredRDSProxyTarget, error) {
	query := `
SELECT proxy_name, target_group_name, db_instance_identifier, port, target_type, registered_at
FROM rds_db_proxy_targets WHERE proxy_name = ?`
	args := []any{proxyName}
	if targetGroupName != "" {
		query += " AND target_group_name = ?"
		args = append(args, targetGroupName)
	}
	query += " ORDER BY db_instance_identifier"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredRDSProxyTarget
	for rows.Next() {
		target, err := scanProxyTarget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *target)
	}
	return out, rows.Err()
}

// DeregisterProxyTarget removes a proxy target row.
func (s *SQLiteStore) DeregisterProxyTarget(ctx context.Context, proxyName, targetGroupName, dbInstanceIdentifier string) error {
	res, err := s.db.ExecContext(ctx, `
DELETE FROM rds_db_proxy_targets
WHERE proxy_name = ? AND target_group_name = ? AND db_instance_identifier = ?`,
		proxyName, targetGroupName, dbInstanceIdentifier,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRDSProxyTargetNotFound
	}
	return nil
}

// ClearRDS removes all RDS rows.
func (s *SQLiteStore) ClearRDS(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		`DELETE FROM rds_db_proxy_targets`,
		`DELETE FROM rds_db_proxies`,
		`DELETE FROM rds_db_instances`,
		`DELETE FROM rds_db_subnet_groups`,
		`DELETE FROM rds_db_parameter_groups`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return tx.Commit()
}
