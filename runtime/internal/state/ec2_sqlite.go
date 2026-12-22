package state

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const vpcSelectCols = `vpc_id, cidr_block, state, enable_dns_support, enable_dns_hostnames,
       default_route_table_id, default_network_acl_id, owner_id, tags_json, created_at`

func newStoredEC2ID(prefix string) (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b), nil
}

func encodeTags(tags map[string]string) (string, error) {
	if tags == nil {
		tags = map[string]string{}
	}
	b, err := json.Marshal(tags)
	if err != nil {
		return "{}", err
	}
	return string(b), nil
}

func decodeTags(raw string) (map[string]string, error) {
	if raw == "" || raw == "{}" {
		return map[string]string{}, nil
	}
	out := map[string]string{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func encodeStringSlice(items []string) (string, error) {
	if items == nil {
		items = []string{}
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]", err
	}
	return string(b), nil
}

func decodeStringSlice(raw string) ([]string, error) {
	if raw == "" || raw == "[]" {
		return []string{}, nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return out, nil
}

// CreateVPC inserts a VPC and its main route table.
func (s *SQLiteStore) CreateVPC(ctx context.Context, vpc StoredEC2VPC, mainRouteTable StoredEC2RouteTable) error {
	tagsJSON, err := encodeTags(vpc.Tags)
	if err != nil {
		return err
	}
	rtTagsJSON, err := encodeTags(mainRouteTable.Tags)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	aclID := strings.TrimSpace(vpc.DefaultNetworkAcl)
	if aclID == "" {
		aclID, err = newStoredEC2ID("acl-")
		if err != nil {
			return err
		}
	}

	_, err = tx.ExecContext(ctx, `
INSERT INTO ec2_vpcs (
  vpc_id, cidr_block, state, enable_dns_support, enable_dns_hostnames,
  default_route_table_id, default_network_acl_id, owner_id, tags_json, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		vpc.VPCID, vpc.CIDRBlock, vpc.State, boolToInt(vpc.EnableDNSSupport), boolToInt(vpc.EnableDNSHostnames),
		mainRouteTable.RouteTableID, aclID, vpc.OwnerID, tagsJSON, vpc.CreatedAt,
	)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
INSERT INTO ec2_route_tables (route_table_id, vpc_id, main, tags_json, created_at)
VALUES (?, ?, 1, ?, ?)`,
		mainRouteTable.RouteTableID, vpc.VPCID, rtTagsJSON, mainRouteTable.CreatedAt,
	)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
INSERT INTO ec2_routes (route_table_id, destination_cidr, gateway_id, state)
VALUES (?, ?, 'local', 'active')`,
		mainRouteTable.RouteTableID, vpc.CIDRBlock,
	)
	if err != nil {
		return err
	}
	assocID := mainRouteTable.RouteTableID + "-main"
	_, err = tx.ExecContext(ctx, `
INSERT INTO ec2_route_table_associations (association_id, route_table_id, subnet_id, main)
VALUES (?, ?, '', 1)`,
		assocID, mainRouteTable.RouteTableID,
	)
	if err != nil {
		return err
	}
	if err := insertNetworkAclTx(ctx, tx, StoredEC2NetworkAcl{
		NetworkAclID: aclID,
		VPCID:        vpc.VPCID,
		IsDefault:    true,
		OwnerID:      vpc.OwnerID,
		CreatedAt:    vpc.CreatedAt,
	}, true); err != nil {
		return err
	}
	return tx.Commit()
}

func scanVPC(row scanner) (*StoredEC2VPC, error) {
	var vpc StoredEC2VPC
	var dnsSupport, dnsHostnames int
	var tagsJSON string
	if err := row.Scan(
		&vpc.VPCID, &vpc.CIDRBlock, &vpc.State, &dnsSupport, &dnsHostnames,
		&vpc.DefaultRouteTable, &vpc.DefaultNetworkAcl, &vpc.OwnerID, &tagsJSON, &vpc.CreatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEC2VPCNotFound
		}
		return nil, err
	}
	vpc.EnableDNSSupport = dnsSupport != 0
	vpc.EnableDNSHostnames = dnsHostnames != 0
	tags, err := decodeTags(tagsJSON)
	if err != nil {
		return nil, err
	}
	vpc.Tags = tags
	return &vpc, nil
}

// GetVPC loads a VPC by ID.
func (s *SQLiteStore) GetVPC(ctx context.Context, vpcID string) (*StoredEC2VPC, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT `+vpcSelectCols+`
FROM ec2_vpcs WHERE vpc_id = ?`, vpcID)
	return scanVPC(row)
}

// ListVPCs returns VPCs optionally filtered by IDs.
func (s *SQLiteStore) ListVPCs(ctx context.Context, vpcIDs []string) ([]StoredEC2VPC, error) {
	query := `
SELECT ` + vpcSelectCols + `
FROM ec2_vpcs`
	var args []any
	if len(vpcIDs) > 0 {
		placeholders := make([]string, len(vpcIDs))
		for i, id := range vpcIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		query += " WHERE vpc_id IN (" + strings.Join(placeholders, ",") + ")"
	}
	query += " ORDER BY vpc_id"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEC2VPC
	for rows.Next() {
		vpc, err := scanVPC(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *vpc)
	}
	return out, rows.Err()
}

// UpdateVPCAttributes updates DNS flags on a VPC.
func (s *SQLiteStore) UpdateVPCAttributes(ctx context.Context, vpcID string, enableDNSSupport, enableDNSHostnames *bool) error {
	if enableDNSSupport == nil && enableDNSHostnames == nil {
		return ErrEC2InvalidParameter
	}
	sets := make([]string, 0, 2)
	args := make([]any, 0, 3)
	if enableDNSSupport != nil {
		sets = append(sets, "enable_dns_support = ?")
		args = append(args, boolToInt(*enableDNSSupport))
	}
	if enableDNSHostnames != nil {
		sets = append(sets, "enable_dns_hostnames = ?")
		args = append(args, boolToInt(*enableDNSHostnames))
	}
	args = append(args, vpcID)
	res, err := s.db.ExecContext(ctx, "UPDATE ec2_vpcs SET "+strings.Join(sets, ", ")+" WHERE vpc_id = ?", args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEC2VPCNotFound
	}
	return nil
}

// DeleteVPC removes a VPC when it has no dependent resources.
func (s *SQLiteStore) DeleteVPC(ctx context.Context, vpcID string) error {
	if _, err := s.GetVPC(ctx, vpcID); err != nil {
		return err
	}
	for _, check := range []struct {
		query string
		arg   string
	}{
		{`SELECT 1 FROM ec2_subnets WHERE vpc_id = ? LIMIT 1`, vpcID},
		{`SELECT 1 FROM ec2_security_groups WHERE vpc_id = ? LIMIT 1`, vpcID},
		{`SELECT 1 FROM ec2_internet_gateways WHERE vpc_id = ? LIMIT 1`, vpcID},
		{`SELECT 1 FROM ec2_vpc_endpoints WHERE vpc_id = ? LIMIT 1`, vpcID},
		{`SELECT 1 FROM ec2_nat_gateways WHERE vpc_id = ? LIMIT 1`, vpcID},
	} {
		var one int
		if err := s.db.QueryRowContext(ctx, check.query, check.arg).Scan(&one); err == nil {
			return ErrEC2DependencyViolation
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	var extraRT int
	if err := s.db.QueryRowContext(ctx, `
SELECT COUNT(*) FROM ec2_route_tables WHERE vpc_id = ? AND main = 0`, vpcID).Scan(&extraRT); err != nil {
		return err
	}
	if extraRT > 0 {
		return ErrEC2DependencyViolation
	}
	var extraACL int
	if err := s.db.QueryRowContext(ctx, `
SELECT COUNT(*) FROM ec2_network_acls WHERE vpc_id = ? AND is_default = 0`, vpcID).Scan(&extraACL); err != nil {
		return err
	}
	if extraACL > 0 {
		return ErrEC2DependencyViolation
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var mainRT, defaultACL string
	if err := tx.QueryRowContext(ctx, `SELECT default_route_table_id, default_network_acl_id FROM ec2_vpcs WHERE vpc_id = ?`, vpcID).Scan(&mainRT, &defaultACL); err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM ec2_route_table_associations WHERE route_table_id = ?`,
		`DELETE FROM ec2_routes WHERE route_table_id = ?`,
		`DELETE FROM ec2_route_tables WHERE route_table_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, mainRT); err != nil {
			return err
		}
	}
	if defaultACL != "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM ec2_network_acl_associations WHERE network_acl_id = ?`, defaultACL); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM ec2_network_acl_entries WHERE network_acl_id = ?`, defaultACL); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM ec2_network_acls WHERE network_acl_id = ?`, defaultACL); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM ec2_vpcs WHERE vpc_id = ?`, vpcID); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateSubnet inserts a subnet and associates it with the VPC default NACL.
func (s *SQLiteStore) CreateSubnet(ctx context.Context, subnet StoredEC2Subnet) error {
	tagsJSON, err := encodeTags(subnet.Tags)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
INSERT INTO ec2_subnets (
  subnet_id, vpc_id, cidr_block, availability_zone, map_public_ip_on_launch,
  state, available_ip_address_count, tags_json, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		subnet.SubnetID, subnet.VPCID, subnet.CIDRBlock, subnet.AvailabilityZone,
		boolToInt(subnet.MapPublicIPOnLaunch), subnet.State, subnet.AvailableIPAddressCount,
		tagsJSON, subnet.CreatedAt,
	); err != nil {
		return err
	}
	var defaultACL string
	if err := tx.QueryRowContext(ctx, `SELECT default_network_acl_id FROM ec2_vpcs WHERE vpc_id = ?`, subnet.VPCID).Scan(&defaultACL); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrEC2VPCNotFound
		}
		return err
	}
	if defaultACL != "" {
		assocID, err := newStoredEC2ID("aclassoc-")
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
INSERT INTO ec2_network_acl_associations (association_id, network_acl_id, subnet_id)
VALUES (?, ?, ?)`, assocID, defaultACL, subnet.SubnetID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanSubnet(row scanner) (*StoredEC2Subnet, error) {
	var subnet StoredEC2Subnet
	var mapPublic int
	var tagsJSON string
	if err := row.Scan(
		&subnet.SubnetID, &subnet.VPCID, &subnet.CIDRBlock, &subnet.AvailabilityZone,
		&mapPublic, &subnet.State, &subnet.AvailableIPAddressCount, &tagsJSON, &subnet.CreatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEC2SubnetNotFound
		}
		return nil, err
	}
	subnet.MapPublicIPOnLaunch = mapPublic != 0
	tags, err := decodeTags(tagsJSON)
	if err != nil {
		return nil, err
	}
	subnet.Tags = tags
	return &subnet, nil
}

// GetSubnet loads a subnet.
func (s *SQLiteStore) GetSubnet(ctx context.Context, subnetID string) (*StoredEC2Subnet, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT subnet_id, vpc_id, cidr_block, availability_zone, map_public_ip_on_launch,
       state, available_ip_address_count, tags_json, created_at
FROM ec2_subnets WHERE subnet_id = ?`, subnetID)
	return scanSubnet(row)
}

// ListSubnets returns subnets filtered by IDs and/or VPC IDs.
func (s *SQLiteStore) ListSubnets(ctx context.Context, subnetIDs, vpcIDs []string) ([]StoredEC2Subnet, error) {
	query := `
SELECT subnet_id, vpc_id, cidr_block, availability_zone, map_public_ip_on_launch,
       state, available_ip_address_count, tags_json, created_at
FROM ec2_subnets`
	var clauses []string
	var args []any
	if len(subnetIDs) > 0 {
		ph := make([]string, len(subnetIDs))
		for i, id := range subnetIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "subnet_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(vpcIDs) > 0 {
		ph := make([]string, len(vpcIDs))
		for i, id := range vpcIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "vpc_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY subnet_id"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEC2Subnet
	for rows.Next() {
		subnet, err := scanSubnet(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *subnet)
	}
	return out, rows.Err()
}

// DeleteSubnet removes a subnet when it is not associated with a route table.
func (s *SQLiteStore) DeleteSubnet(ctx context.Context, subnetID string) error {
	if _, err := s.GetSubnet(ctx, subnetID); err != nil {
		return err
	}
	var assoc int
	if err := s.db.QueryRowContext(ctx, `
SELECT COUNT(*) FROM ec2_route_table_associations WHERE subnet_id = ? AND main = 0`, subnetID).Scan(&assoc); err != nil {
		return err
	}
	if assoc > 0 {
		return ErrEC2DependencyViolation
	}
	var nats int
	if err := s.db.QueryRowContext(ctx, `
SELECT COUNT(*) FROM ec2_nat_gateways WHERE subnet_id = ?`, subnetID).Scan(&nats); err != nil {
		return err
	}
	if nats > 0 {
		return ErrEC2DependencyViolation
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM ec2_network_acl_associations WHERE subnet_id = ?`, subnetID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM ec2_subnets WHERE subnet_id = ?`, subnetID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEC2SubnetNotFound
	}
	return tx.Commit()
}

func (s *SQLiteStore) loadSecurityGroupRules(ctx context.Context, groupID string) ([]StoredEC2SecurityGroupRule, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT rule_id, group_id, is_egress, ip_protocol, from_port, to_port, cidr_ipv4, source_group_id, description
FROM ec2_security_group_rules WHERE group_id = ? ORDER BY rule_id`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEC2SecurityGroupRule
	for rows.Next() {
		var rule StoredEC2SecurityGroupRule
		var isEgress int
		if err := rows.Scan(
			&rule.RuleID, &rule.GroupID, &isEgress, &rule.IPProtocol, &rule.FromPort, &rule.ToPort,
			&rule.CIDRIPv4, &rule.SourceGroupID, &rule.Description,
		); err != nil {
			return nil, err
		}
		rule.IsEgress = isEgress != 0
		out = append(out, rule)
	}
	return out, rows.Err()
}

// CreateSecurityGroup inserts a security group.
func (s *SQLiteStore) CreateSecurityGroup(ctx context.Context, sg StoredEC2SecurityGroup) error {
	tagsJSON, err := encodeTags(sg.Tags)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO ec2_security_groups (group_id, vpc_id, group_name, description, tags_json, created_at)
VALUES (?, ?, ?, ?, ?, ?)`,
		sg.GroupID, sg.VPCID, sg.GroupName, sg.Description, tagsJSON, sg.CreatedAt,
	)
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return fmt.Errorf("%w: group name already exists", ErrEC2InvalidParameter)
	}
	return err
}

func scanSecurityGroup(ctx context.Context, s *SQLiteStore, row scanner) (*StoredEC2SecurityGroup, error) {
	var sg StoredEC2SecurityGroup
	var tagsJSON string
	if err := row.Scan(&sg.GroupID, &sg.VPCID, &sg.GroupName, &sg.Description, &tagsJSON, &sg.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEC2SecurityGroupNotFound
		}
		return nil, err
	}
	tags, err := decodeTags(tagsJSON)
	if err != nil {
		return nil, err
	}
	sg.Tags = tags
	rules, err := s.loadSecurityGroupRules(ctx, sg.GroupID)
	if err != nil {
		return nil, err
	}
	sg.Rules = rules
	return &sg, nil
}

// GetSecurityGroup loads a security group with rules.
func (s *SQLiteStore) GetSecurityGroup(ctx context.Context, groupID string) (*StoredEC2SecurityGroup, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT group_id, vpc_id, group_name, description, tags_json, created_at
FROM ec2_security_groups WHERE group_id = ?`, groupID)
	return scanSecurityGroup(ctx, s, row)
}

// ListSecurityGroups returns security groups with optional filters.
func (s *SQLiteStore) ListSecurityGroups(ctx context.Context, groupIDs, vpcIDs, groupNames []string) ([]StoredEC2SecurityGroup, error) {
	query := `
SELECT group_id, vpc_id, group_name, description, tags_json, created_at
FROM ec2_security_groups`
	var clauses []string
	var args []any
	if len(groupIDs) > 0 {
		ph := make([]string, len(groupIDs))
		for i, id := range groupIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "group_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(vpcIDs) > 0 {
		ph := make([]string, len(vpcIDs))
		for i, id := range vpcIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "vpc_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(groupNames) > 0 {
		ph := make([]string, len(groupNames))
		for i, id := range groupNames {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "group_name IN ("+strings.Join(ph, ",")+")")
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY group_id"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var groupID string
		var vpcID, groupName, description, tagsJSON, createdAt string
		if err := rows.Scan(&groupID, &vpcID, &groupName, &description, &tagsJSON, &createdAt); err != nil {
			return nil, err
		}
		ids = append(ids, groupID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []StoredEC2SecurityGroup
	for _, id := range ids {
		sg, err := s.GetSecurityGroup(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, *sg)
	}
	return out, nil
}

// AddSecurityGroupRules appends ingress/egress rules.
func (s *SQLiteStore) AddSecurityGroupRules(ctx context.Context, groupID string, rules []StoredEC2SecurityGroupRule) error {
	if _, err := s.GetSecurityGroup(ctx, groupID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, rule := range rules {
		_, err := tx.ExecContext(ctx, `
INSERT INTO ec2_security_group_rules (
  rule_id, group_id, is_egress, ip_protocol, from_port, to_port, cidr_ipv4, source_group_id, description
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			rule.RuleID, groupID, boolToInt(rule.IsEgress), rule.IPProtocol, rule.FromPort, rule.ToPort,
			rule.CIDRIPv4, rule.SourceGroupID, rule.Description,
		)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RemoveSecurityGroupRules deletes matching rules.
func (s *SQLiteStore) RemoveSecurityGroupRules(ctx context.Context, groupID string, rules []StoredEC2SecurityGroupRule) error {
	if _, err := s.GetSecurityGroup(ctx, groupID); err != nil {
		return err
	}
	for _, rule := range rules {
		_, err := s.db.ExecContext(ctx, `
DELETE FROM ec2_security_group_rules
WHERE group_id = ? AND is_egress = ? AND ip_protocol = ? AND from_port = ? AND to_port = ?
  AND cidr_ipv4 = ? AND source_group_id = ?`,
			groupID, boolToInt(rule.IsEgress), rule.IPProtocol, rule.FromPort, rule.ToPort,
			rule.CIDRIPv4, rule.SourceGroupID,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// DeleteSecurityGroup removes a security group.
func (s *SQLiteStore) DeleteSecurityGroup(ctx context.Context, groupID string) error {
	if _, err := s.GetSecurityGroup(ctx, groupID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM ec2_security_group_rules WHERE group_id = ?`, groupID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM ec2_security_groups WHERE group_id = ?`, groupID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEC2SecurityGroupNotFound
	}
	return tx.Commit()
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// CreateInternetGateway inserts an internet gateway.
func (s *SQLiteStore) CreateInternetGateway(ctx context.Context, igw StoredEC2InternetGateway) error {
	tagsJSON, err := encodeTags(igw.Tags)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO ec2_internet_gateways (igw_id, vpc_id, state, tags_json, created_at)
VALUES (?, ?, ?, ?, ?)`,
		igw.IGWID, igw.VPCID, igw.State, tagsJSON, igw.CreatedAt,
	)
	return err
}

func scanInternetGateway(row scanner) (*StoredEC2InternetGateway, error) {
	var igw StoredEC2InternetGateway
	var tagsJSON string
	if err := row.Scan(&igw.IGWID, &igw.VPCID, &igw.State, &tagsJSON, &igw.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEC2InternetGatewayNotFound
		}
		return nil, err
	}
	tags, err := decodeTags(tagsJSON)
	if err != nil {
		return nil, err
	}
	igw.Tags = tags
	return &igw, nil
}

// GetInternetGateway loads an internet gateway.
func (s *SQLiteStore) GetInternetGateway(ctx context.Context, igwID string) (*StoredEC2InternetGateway, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT igw_id, vpc_id, state, tags_json, created_at FROM ec2_internet_gateways WHERE igw_id = ?`, igwID)
	return scanInternetGateway(row)
}

// ListInternetGateways returns internet gateways with optional filters.
func (s *SQLiteStore) ListInternetGateways(ctx context.Context, igwIDs, vpcIDs []string) ([]StoredEC2InternetGateway, error) {
	query := `SELECT igw_id, vpc_id, state, tags_json, created_at FROM ec2_internet_gateways`
	var clauses []string
	var args []any
	if len(igwIDs) > 0 {
		ph := make([]string, len(igwIDs))
		for i, id := range igwIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "igw_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(vpcIDs) > 0 {
		ph := make([]string, len(vpcIDs))
		for i, id := range vpcIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "vpc_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY igw_id"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEC2InternetGateway
	for rows.Next() {
		igw, err := scanInternetGateway(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *igw)
	}
	return out, rows.Err()
}

// AttachInternetGateway binds an IGW to a VPC.
func (s *SQLiteStore) AttachInternetGateway(ctx context.Context, igwID, vpcID string) error {
	if _, err := s.GetInternetGateway(ctx, igwID); err != nil {
		return err
	}
	if _, err := s.GetVPC(ctx, vpcID); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE ec2_internet_gateways SET vpc_id = ? WHERE igw_id = ?`, vpcID, igwID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEC2InternetGatewayNotFound
	}
	return nil
}

// DetachInternetGateway unbinds an IGW from a VPC.
func (s *SQLiteStore) DetachInternetGateway(ctx context.Context, igwID, vpcID string) error {
	igw, err := s.GetInternetGateway(ctx, igwID)
	if err != nil {
		return err
	}
	if igw.VPCID != vpcID {
		return ErrEC2InvalidParameter
	}
	_, err = s.db.ExecContext(ctx, `UPDATE ec2_internet_gateways SET vpc_id = '' WHERE igw_id = ?`, igwID)
	return err
}

// DeleteInternetGateway removes an unattached or detached IGW.
func (s *SQLiteStore) DeleteInternetGateway(ctx context.Context, igwID string) error {
	igw, err := s.GetInternetGateway(ctx, igwID)
	if err != nil {
		return err
	}
	if igw.VPCID != "" {
		return ErrEC2DependencyViolation
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM ec2_internet_gateways WHERE igw_id = ?`, igwID)
	return err
}

func (s *SQLiteStore) loadRoutes(ctx context.Context, routeTableID string) ([]StoredEC2Route, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT route_table_id, destination_cidr, gateway_id, nat_gateway_id, state
FROM ec2_routes WHERE route_table_id = ? ORDER BY destination_cidr`, routeTableID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEC2Route
	for rows.Next() {
		var route StoredEC2Route
		if err := rows.Scan(&route.RouteTableID, &route.DestinationCIDR, &route.GatewayID, &route.NatGatewayID, &route.State); err != nil {
			return nil, err
		}
		out = append(out, route)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) loadAssociations(ctx context.Context, routeTableID string) ([]StoredEC2RouteTableAssociation, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT association_id, route_table_id, subnet_id, main
FROM ec2_route_table_associations WHERE route_table_id = ? ORDER BY association_id`, routeTableID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEC2RouteTableAssociation
	for rows.Next() {
		var assoc StoredEC2RouteTableAssociation
		var main int
		if err := rows.Scan(&assoc.AssociationID, &assoc.RouteTableID, &assoc.SubnetID, &main); err != nil {
			return nil, err
		}
		assoc.Main = main != 0
		out = append(out, assoc)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) hydrateRouteTable(ctx context.Context, rt *StoredEC2RouteTable) error {
	routes, err := s.loadRoutes(ctx, rt.RouteTableID)
	if err != nil {
		return err
	}
	rt.Routes = routes
	assocs, err := s.loadAssociations(ctx, rt.RouteTableID)
	if err != nil {
		return err
	}
	rt.Associations = assocs
	return nil
}

// CreateRouteTable inserts a route table with a local route.
func (s *SQLiteStore) CreateRouteTable(ctx context.Context, rt StoredEC2RouteTable) error {
	vpc, err := s.GetVPC(ctx, rt.VPCID)
	if err != nil {
		return err
	}
	tagsJSON, err := encodeTags(rt.Tags)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `
INSERT INTO ec2_route_tables (route_table_id, vpc_id, main, tags_json, created_at)
VALUES (?, ?, 0, ?, ?)`,
		rt.RouteTableID, rt.VPCID, tagsJSON, rt.CreatedAt,
	)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
INSERT INTO ec2_routes (route_table_id, destination_cidr, gateway_id, state)
VALUES (?, ?, 'local', 'active')`,
		rt.RouteTableID, vpc.CIDRBlock,
	)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func scanRouteTable(row scanner) (*StoredEC2RouteTable, error) {
	var rt StoredEC2RouteTable
	var main int
	var tagsJSON string
	if err := row.Scan(&rt.RouteTableID, &rt.VPCID, &main, &tagsJSON, &rt.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEC2RouteTableNotFound
		}
		return nil, err
	}
	rt.Main = main != 0
	tags, err := decodeTags(tagsJSON)
	if err != nil {
		return nil, err
	}
	rt.Tags = tags
	return &rt, nil
}

// GetRouteTable loads a route table with routes and associations.
func (s *SQLiteStore) GetRouteTable(ctx context.Context, routeTableID string) (*StoredEC2RouteTable, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT route_table_id, vpc_id, main, tags_json, created_at
FROM ec2_route_tables WHERE route_table_id = ?`, routeTableID)
	rt, err := scanRouteTable(row)
	if err != nil {
		return nil, err
	}
	if err := s.hydrateRouteTable(ctx, rt); err != nil {
		return nil, err
	}
	return rt, nil
}

// ListRouteTables returns route tables with optional filters.
func (s *SQLiteStore) ListRouteTables(ctx context.Context, routeTableIDs, vpcIDs []string) ([]StoredEC2RouteTable, error) {
	query := `
SELECT route_table_id, vpc_id, main, tags_json, created_at
FROM ec2_route_tables`
	var clauses []string
	var args []any
	if len(routeTableIDs) > 0 {
		ph := make([]string, len(routeTableIDs))
		for i, id := range routeTableIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "route_table_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(vpcIDs) > 0 {
		ph := make([]string, len(vpcIDs))
		for i, id := range vpcIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "vpc_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY route_table_id"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var routeTableID string
		var vpcID, tagsJSON, createdAt string
		var main int
		if err := rows.Scan(&routeTableID, &vpcID, &main, &tagsJSON, &createdAt); err != nil {
			return nil, err
		}
		ids = append(ids, routeTableID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []StoredEC2RouteTable
	for _, id := range ids {
		rt, err := s.GetRouteTable(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, *rt)
	}
	return out, nil
}

// DeleteRouteTable removes a non-main route table.
func (s *SQLiteStore) DeleteRouteTable(ctx context.Context, routeTableID string) error {
	rt, err := s.GetRouteTable(ctx, routeTableID)
	if err != nil {
		return err
	}
	if rt.Main {
		return ErrEC2DependencyViolation
	}
	for _, assoc := range rt.Associations {
		if assoc.SubnetID != "" {
			return ErrEC2DependencyViolation
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		`DELETE FROM ec2_route_table_associations WHERE route_table_id = ?`,
		`DELETE FROM ec2_routes WHERE route_table_id = ?`,
		`DELETE FROM ec2_route_tables WHERE route_table_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, routeTableID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// PutRoute upserts a route (non-local).
func (s *SQLiteStore) PutRoute(ctx context.Context, route StoredEC2Route) error {
	if _, err := s.GetRouteTable(ctx, route.RouteTableID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO ec2_routes (route_table_id, destination_cidr, gateway_id, nat_gateway_id, state)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(route_table_id, destination_cidr) DO UPDATE SET gateway_id = excluded.gateway_id, nat_gateway_id = excluded.nat_gateway_id, state = excluded.state`,
		route.RouteTableID, route.DestinationCIDR, route.GatewayID, route.NatGatewayID, route.State,
	)
	return err
}

// DeleteRoute removes a non-local route.
func (s *SQLiteStore) DeleteRoute(ctx context.Context, routeTableID, destinationCIDR string) error {
	res, err := s.db.ExecContext(ctx, `
DELETE FROM ec2_routes WHERE route_table_id = ? AND destination_cidr = ? AND gateway_id != 'local'`,
		routeTableID, destinationCIDR,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEC2InvalidParameter
	}
	return nil
}

// AssociateRouteTable links a subnet to a route table.
func (s *SQLiteStore) AssociateRouteTable(ctx context.Context, assoc StoredEC2RouteTableAssociation) error {
	if _, err := s.GetRouteTable(ctx, assoc.RouteTableID); err != nil {
		return err
	}
	if assoc.SubnetID != "" {
		if _, err := s.GetSubnet(ctx, assoc.SubnetID); err != nil {
			return err
		}
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO ec2_route_table_associations (association_id, route_table_id, subnet_id, main)
VALUES (?, ?, ?, ?)`,
		assoc.AssociationID, assoc.RouteTableID, assoc.SubnetID, boolToInt(assoc.Main),
	)
	return err
}

// DisassociateRouteTable removes a subnet association.
func (s *SQLiteStore) DisassociateRouteTable(ctx context.Context, associationID string) error {
	res, err := s.db.ExecContext(ctx, `
DELETE FROM ec2_route_table_associations WHERE association_id = ? AND main = 0`, associationID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEC2InvalidParameter
	}
	return nil
}

const vpcEndpointSelectCols = `vpc_endpoint_id, vpc_id, service_name, endpoint_type, state, route_table_ids_json, subnet_ids_json, security_group_ids_json, network_interface_ids_json, private_dns_enabled, tags_json, created_at`

func encodeVpcEndpointSlices(ep StoredEC2VpcEndpoint) (rtJSON, subnetJSON, sgJSON, eniJSON, tagsJSON string, err error) {
	tagsJSON, err = encodeTags(ep.Tags)
	if err != nil {
		return "", "", "", "", "", err
	}
	rtJSON, err = encodeStringSlice(ep.RouteTableIDs)
	if err != nil {
		return "", "", "", "", "", err
	}
	subnetJSON, err = encodeStringSlice(ep.SubnetIDs)
	if err != nil {
		return "", "", "", "", "", err
	}
	sgJSON, err = encodeStringSlice(ep.SecurityGroupIDs)
	if err != nil {
		return "", "", "", "", "", err
	}
	eniJSON, err = encodeStringSlice(ep.NetworkInterfaceIDs)
	if err != nil {
		return "", "", "", "", "", err
	}
	return rtJSON, subnetJSON, sgJSON, eniJSON, tagsJSON, nil
}

// CreateVpcEndpoint inserts a gateway or interface endpoint.
func (s *SQLiteStore) CreateVpcEndpoint(ctx context.Context, ep StoredEC2VpcEndpoint) error {
	if _, err := s.GetVPC(ctx, ep.VPCID); err != nil {
		return err
	}
	rtJSON, subnetJSON, sgJSON, eniJSON, tagsJSON, err := encodeVpcEndpointSlices(ep)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO ec2_vpc_endpoints (
  vpc_endpoint_id, vpc_id, service_name, endpoint_type, state, route_table_ids_json,
  subnet_ids_json, security_group_ids_json, network_interface_ids_json, private_dns_enabled,
  tags_json, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ep.VPCEndpointID, ep.VPCID, ep.ServiceName, ep.EndpointType, ep.State, rtJSON,
		subnetJSON, sgJSON, eniJSON, boolToInt(ep.PrivateDNSEnabled), tagsJSON, ep.CreatedAt,
	)
	return err
}

func scanVpcEndpoint(row scanner) (*StoredEC2VpcEndpoint, error) {
	var ep StoredEC2VpcEndpoint
	var rtJSON, subnetJSON, sgJSON, eniJSON, tagsJSON string
	var privateDNS int
	if err := row.Scan(
		&ep.VPCEndpointID, &ep.VPCID, &ep.ServiceName, &ep.EndpointType, &ep.State, &rtJSON,
		&subnetJSON, &sgJSON, &eniJSON, &privateDNS, &tagsJSON, &ep.CreatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEC2VpcEndpointNotFound
		}
		return nil, err
	}
	var err error
	if ep.RouteTableIDs, err = decodeStringSlice(rtJSON); err != nil {
		return nil, err
	}
	if ep.SubnetIDs, err = decodeStringSlice(subnetJSON); err != nil {
		return nil, err
	}
	if ep.SecurityGroupIDs, err = decodeStringSlice(sgJSON); err != nil {
		return nil, err
	}
	if ep.NetworkInterfaceIDs, err = decodeStringSlice(eniJSON); err != nil {
		return nil, err
	}
	ep.PrivateDNSEnabled = privateDNS != 0
	if ep.Tags, err = decodeTags(tagsJSON); err != nil {
		return nil, err
	}
	return &ep, nil
}

// GetVpcEndpoint loads a VPC endpoint.
func (s *SQLiteStore) GetVpcEndpoint(ctx context.Context, vpcEndpointID string) (*StoredEC2VpcEndpoint, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT `+vpcEndpointSelectCols+`
FROM ec2_vpc_endpoints WHERE vpc_endpoint_id = ?`, vpcEndpointID)
	return scanVpcEndpoint(row)
}

// ListVpcEndpoints returns endpoints with optional filters.
func (s *SQLiteStore) ListVpcEndpoints(ctx context.Context, vpcEndpointIDs, vpcIDs []string) ([]StoredEC2VpcEndpoint, error) {
	query := `
SELECT ` + vpcEndpointSelectCols + `
FROM ec2_vpc_endpoints`
	var clauses []string
	var args []any
	if len(vpcEndpointIDs) > 0 {
		ph := make([]string, len(vpcEndpointIDs))
		for i, id := range vpcEndpointIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "vpc_endpoint_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(vpcIDs) > 0 {
		ph := make([]string, len(vpcIDs))
		for i, id := range vpcIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "vpc_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY vpc_endpoint_id"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEC2VpcEndpoint
	for rows.Next() {
		ep, err := scanVpcEndpoint(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *ep)
	}
	return out, rows.Err()
}

// UpdateVpcEndpointRouteTables replaces route table associations on an endpoint.
func (s *SQLiteStore) UpdateVpcEndpointRouteTables(ctx context.Context, vpcEndpointID string, routeTableIDs []string) error {
	if _, err := s.GetVpcEndpoint(ctx, vpcEndpointID); err != nil {
		return err
	}
	rtJSON, err := encodeStringSlice(routeTableIDs)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE ec2_vpc_endpoints SET route_table_ids_json = ? WHERE vpc_endpoint_id = ?`, rtJSON, vpcEndpointID)
	return err
}

// UpdateVpcEndpoint replaces mutable endpoint associations.
func (s *SQLiteStore) UpdateVpcEndpoint(ctx context.Context, ep StoredEC2VpcEndpoint) error {
	if _, err := s.GetVpcEndpoint(ctx, ep.VPCEndpointID); err != nil {
		return err
	}
	rtJSON, subnetJSON, sgJSON, eniJSON, tagsJSON, err := encodeVpcEndpointSlices(ep)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
UPDATE ec2_vpc_endpoints SET
  route_table_ids_json = ?, subnet_ids_json = ?, security_group_ids_json = ?,
  network_interface_ids_json = ?, private_dns_enabled = ?, tags_json = ?
WHERE vpc_endpoint_id = ?`,
		rtJSON, subnetJSON, sgJSON, eniJSON, boolToInt(ep.PrivateDNSEnabled), tagsJSON, ep.VPCEndpointID,
	)
	return err
}

// DeleteVpcEndpoint removes a VPC endpoint.
func (s *SQLiteStore) DeleteVpcEndpoint(ctx context.Context, vpcEndpointID string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ec2_vpc_endpoints WHERE vpc_endpoint_id = ?`, vpcEndpointID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEC2VpcEndpointNotFound
	}
	return nil
}

const addressSelectCols = `allocation_id, public_ip, domain, association_id, network_interface_id, private_ip, nat_gateway_id, tags_json, created_at`

func scanAddress(row scanner) (*StoredEC2Address, error) {
	var addr StoredEC2Address
	var tagsJSON string
	if err := row.Scan(
		&addr.AllocationID, &addr.PublicIP, &addr.Domain, &addr.AssociationID,
		&addr.NetworkInterfaceID, &addr.PrivateIP, &addr.NatGatewayID, &tagsJSON, &addr.CreatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEC2AddressNotFound
		}
		return nil, err
	}
	tags, err := decodeTags(tagsJSON)
	if err != nil {
		return nil, err
	}
	addr.Tags = tags
	return &addr, nil
}

// CreateAddress inserts a VPC Elastic IP allocation.
func (s *SQLiteStore) CreateAddress(ctx context.Context, addr StoredEC2Address) error {
	tagsJSON, err := encodeTags(addr.Tags)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO ec2_addresses (`+addressSelectCols+`)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		addr.AllocationID, addr.PublicIP, addr.Domain, addr.AssociationID,
		addr.NetworkInterfaceID, addr.PrivateIP, addr.NatGatewayID, tagsJSON, addr.CreatedAt,
	)
	return err
}

// GetAddress loads an Elastic IP allocation.
func (s *SQLiteStore) GetAddress(ctx context.Context, allocationID string) (*StoredEC2Address, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT `+addressSelectCols+`
FROM ec2_addresses WHERE allocation_id = ?`, allocationID)
	return scanAddress(row)
}

// ListAddresses returns Elastic IPs with optional filters.
func (s *SQLiteStore) ListAddresses(ctx context.Context, allocationIDs, publicIPs []string) ([]StoredEC2Address, error) {
	query := `SELECT ` + addressSelectCols + ` FROM ec2_addresses`
	var clauses []string
	var args []any
	if len(allocationIDs) > 0 {
		ph := make([]string, len(allocationIDs))
		for i, id := range allocationIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "allocation_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(publicIPs) > 0 {
		ph := make([]string, len(publicIPs))
		for i, ip := range publicIPs {
			ph[i] = "?"
			args = append(args, ip)
		}
		clauses = append(clauses, "public_ip IN ("+strings.Join(ph, ",")+")")
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY allocation_id"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEC2Address
	for rows.Next() {
		addr, err := scanAddress(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *addr)
	}
	return out, rows.Err()
}

// UpdateAddress replaces association fields on an Elastic IP.
func (s *SQLiteStore) UpdateAddress(ctx context.Context, addr StoredEC2Address) error {
	if _, err := s.GetAddress(ctx, addr.AllocationID); err != nil {
		return err
	}
	tagsJSON, err := encodeTags(addr.Tags)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
UPDATE ec2_addresses SET
  association_id = ?, network_interface_id = ?, private_ip = ?, nat_gateway_id = ?, tags_json = ?
WHERE allocation_id = ?`,
		addr.AssociationID, addr.NetworkInterfaceID, addr.PrivateIP, addr.NatGatewayID, tagsJSON, addr.AllocationID,
	)
	return err
}

// DeleteAddress releases an unassociated Elastic IP.
func (s *SQLiteStore) DeleteAddress(ctx context.Context, allocationID string) error {
	addr, err := s.GetAddress(ctx, allocationID)
	if err != nil {
		return err
	}
	if addr.AssociationID != "" || addr.NatGatewayID != "" {
		return ErrEC2DependencyViolation
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM ec2_addresses WHERE allocation_id = ?`, allocationID)
	return err
}

const natGatewaySelectCols = `nat_gateway_id, subnet_id, vpc_id, state, allocation_id, network_interface_id, private_ip, public_ip, connectivity_type, tags_json, created_at`

func scanNatGateway(row scanner) (*StoredEC2NatGateway, error) {
	var nat StoredEC2NatGateway
	var tagsJSON string
	if err := row.Scan(
		&nat.NatGatewayID, &nat.SubnetID, &nat.VPCID, &nat.State, &nat.AllocationID,
		&nat.NetworkInterfaceID, &nat.PrivateIP, &nat.PublicIP, &nat.ConnectivityType,
		&tagsJSON, &nat.CreatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEC2NatGatewayNotFound
		}
		return nil, err
	}
	tags, err := decodeTags(tagsJSON)
	if err != nil {
		return nil, err
	}
	nat.Tags = tags
	return &nat, nil
}

// CreateNatGateway inserts a NAT gateway and associates its Elastic IP.
func (s *SQLiteStore) CreateNatGateway(ctx context.Context, nat StoredEC2NatGateway) error {
	if _, err := s.GetSubnet(ctx, nat.SubnetID); err != nil {
		return err
	}
	addr, err := s.GetAddress(ctx, nat.AllocationID)
	if err != nil {
		return err
	}
	if addr.AssociationID != "" || addr.NatGatewayID != "" {
		return ErrEC2InvalidParameter
	}
	tagsJSON, err := encodeTags(nat.Tags)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `
INSERT INTO ec2_nat_gateways (`+natGatewaySelectCols+`)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		nat.NatGatewayID, nat.SubnetID, nat.VPCID, nat.State, nat.AllocationID,
		nat.NetworkInterfaceID, nat.PrivateIP, nat.PublicIP, nat.ConnectivityType,
		tagsJSON, nat.CreatedAt,
	)
	if err != nil {
		return err
	}
	addrTagsJSON, err := encodeTags(addr.Tags)
	if err != nil {
		return err
	}
	assocID := "eipassoc-" + strings.TrimPrefix(nat.NatGatewayID, "nat-")
	_, err = tx.ExecContext(ctx, `
UPDATE ec2_addresses SET
  association_id = ?, network_interface_id = ?, private_ip = ?, nat_gateway_id = ?, tags_json = ?
WHERE allocation_id = ?`,
		assocID, nat.NetworkInterfaceID, nat.PrivateIP, nat.NatGatewayID, addrTagsJSON, nat.AllocationID,
	)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// GetNatGateway loads a NAT gateway.
func (s *SQLiteStore) GetNatGateway(ctx context.Context, natGatewayID string) (*StoredEC2NatGateway, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT `+natGatewaySelectCols+`
FROM ec2_nat_gateways WHERE nat_gateway_id = ?`, natGatewayID)
	return scanNatGateway(row)
}

// ListNatGateways returns NAT gateways with optional filters.
func (s *SQLiteStore) ListNatGateways(ctx context.Context, natGatewayIDs, vpcIDs, subnetIDs []string) ([]StoredEC2NatGateway, error) {
	query := `SELECT ` + natGatewaySelectCols + ` FROM ec2_nat_gateways`
	var clauses []string
	var args []any
	if len(natGatewayIDs) > 0 {
		ph := make([]string, len(natGatewayIDs))
		for i, id := range natGatewayIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "nat_gateway_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(vpcIDs) > 0 {
		ph := make([]string, len(vpcIDs))
		for i, id := range vpcIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "vpc_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(subnetIDs) > 0 {
		ph := make([]string, len(subnetIDs))
		for i, id := range subnetIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "subnet_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY nat_gateway_id"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEC2NatGateway
	for rows.Next() {
		nat, err := scanNatGateway(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *nat)
	}
	return out, rows.Err()
}

// DeleteNatGateway removes a NAT gateway and disassociates its Elastic IP.
func (s *SQLiteStore) DeleteNatGateway(ctx context.Context, natGatewayID string) error {
	nat, err := s.GetNatGateway(ctx, natGatewayID)
	if err != nil {
		return err
	}
	var routeCount int
	if err := s.db.QueryRowContext(ctx, `
SELECT COUNT(*) FROM ec2_routes WHERE nat_gateway_id = ?`, natGatewayID).Scan(&routeCount); err != nil {
		return err
	}
	if routeCount > 0 {
		return ErrEC2DependencyViolation
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM ec2_nat_gateways WHERE nat_gateway_id = ?`, natGatewayID); err != nil {
		return err
	}
	if nat.AllocationID != "" {
		if _, err := tx.ExecContext(ctx, `
UPDATE ec2_addresses SET association_id = '', network_interface_id = '', private_ip = '', nat_gateway_id = ''
WHERE allocation_id = ?`, nat.AllocationID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const networkAclSelectCols = `network_acl_id, vpc_id, is_default, owner_id, tags_json, created_at`

func insertNetworkAclTx(ctx context.Context, tx *sql.Tx, acl StoredEC2NetworkAcl, includeAllowAll bool) error {
	tagsJSON, err := encodeTags(acl.Tags)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO ec2_network_acls (network_acl_id, vpc_id, is_default, owner_id, tags_json, created_at)
VALUES (?, ?, ?, ?, ?, ?)`,
		acl.NetworkAclID, acl.VPCID, boolToInt(acl.IsDefault), acl.OwnerID, tagsJSON, acl.CreatedAt); err != nil {
		return err
	}
	var entries []StoredEC2NetworkAclEntry
	if includeAllowAll {
		entries = append(entries,
			StoredEC2NetworkAclEntry{NetworkAclID: acl.NetworkAclID, RuleNumber: 100, Protocol: "-1", RuleAction: "allow", Egress: false, CidrBlock: "0.0.0.0/0"},
			StoredEC2NetworkAclEntry{NetworkAclID: acl.NetworkAclID, RuleNumber: 100, Protocol: "-1", RuleAction: "allow", Egress: true, CidrBlock: "0.0.0.0/0"},
		)
	}
	entries = append(entries,
		StoredEC2NetworkAclEntry{NetworkAclID: acl.NetworkAclID, RuleNumber: 32767, Protocol: "-1", RuleAction: "deny", Egress: false, CidrBlock: "0.0.0.0/0"},
		StoredEC2NetworkAclEntry{NetworkAclID: acl.NetworkAclID, RuleNumber: 32767, Protocol: "-1", RuleAction: "deny", Egress: true, CidrBlock: "0.0.0.0/0"},
	)
	for _, entry := range entries {
		if err := putNetworkAclEntryTx(ctx, tx, entry); err != nil {
			return err
		}
	}
	return nil
}

func putNetworkAclEntryTx(ctx context.Context, tx *sql.Tx, entry StoredEC2NetworkAclEntry) error {
	_, err := tx.ExecContext(ctx, `
INSERT INTO ec2_network_acl_entries (
  network_acl_id, rule_number, is_egress, protocol, rule_action, cidr_block, ipv6_cidr_block, from_port, to_port
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(network_acl_id, rule_number, is_egress) DO UPDATE SET
  protocol = excluded.protocol,
  rule_action = excluded.rule_action,
  cidr_block = excluded.cidr_block,
  ipv6_cidr_block = excluded.ipv6_cidr_block,
  from_port = excluded.from_port,
  to_port = excluded.to_port`,
		entry.NetworkAclID, entry.RuleNumber, boolToInt(entry.Egress), entry.Protocol, entry.RuleAction,
		entry.CidrBlock, entry.Ipv6CidrBlock, entry.FromPort, entry.ToPort)
	return err
}

func scanNetworkAcl(row scanner) (*StoredEC2NetworkAcl, error) {
	var acl StoredEC2NetworkAcl
	var isDefault int
	var tagsJSON string
	if err := row.Scan(&acl.NetworkAclID, &acl.VPCID, &isDefault, &acl.OwnerID, &tagsJSON, &acl.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrEC2NetworkAclNotFound
		}
		return nil, err
	}
	acl.IsDefault = isDefault != 0
	tags, err := decodeTags(tagsJSON)
	if err != nil {
		return nil, err
	}
	acl.Tags = tags
	return &acl, nil
}

func (s *SQLiteStore) hydrateNetworkAcl(ctx context.Context, acl *StoredEC2NetworkAcl) error {
	entryRows, err := s.db.QueryContext(ctx, `
SELECT network_acl_id, rule_number, is_egress, protocol, rule_action, cidr_block, ipv6_cidr_block, from_port, to_port
FROM ec2_network_acl_entries WHERE network_acl_id = ? ORDER BY is_egress, rule_number`, acl.NetworkAclID)
	if err != nil {
		return err
	}
	for entryRows.Next() {
		var entry StoredEC2NetworkAclEntry
		var egress int
		if err := entryRows.Scan(
			&entry.NetworkAclID, &entry.RuleNumber, &egress, &entry.Protocol, &entry.RuleAction,
			&entry.CidrBlock, &entry.Ipv6CidrBlock, &entry.FromPort, &entry.ToPort,
		); err != nil {
			_ = entryRows.Close()
			return err
		}
		entry.Egress = egress != 0
		acl.Entries = append(acl.Entries, entry)
	}
	if err := entryRows.Err(); err != nil {
		_ = entryRows.Close()
		return err
	}
	if err := entryRows.Close(); err != nil {
		return err
	}
	assocRows, err := s.db.QueryContext(ctx, `
SELECT association_id, network_acl_id, subnet_id
FROM ec2_network_acl_associations WHERE network_acl_id = ? ORDER BY subnet_id`, acl.NetworkAclID)
	if err != nil {
		return err
	}
	defer assocRows.Close()
	for assocRows.Next() {
		var assoc StoredEC2NetworkAclAssociation
		if err := assocRows.Scan(&assoc.AssociationID, &assoc.NetworkAclID, &assoc.SubnetID); err != nil {
			return err
		}
		acl.Associations = append(acl.Associations, assoc)
	}
	return assocRows.Err()
}

// CreateNetworkAcl inserts a custom network ACL with AWS default deny rules.
func (s *SQLiteStore) CreateNetworkAcl(ctx context.Context, acl StoredEC2NetworkAcl) error {
	if _, err := s.GetVPC(ctx, acl.VPCID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := insertNetworkAclTx(ctx, tx, acl, false); err != nil {
		return err
	}
	return tx.Commit()
}

// GetNetworkAcl loads a network ACL with entries and associations.
func (s *SQLiteStore) GetNetworkAcl(ctx context.Context, networkAclID string) (*StoredEC2NetworkAcl, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+networkAclSelectCols+` FROM ec2_network_acls WHERE network_acl_id = ?`, networkAclID)
	acl, err := scanNetworkAcl(row)
	if err != nil {
		return nil, err
	}
	if err := s.hydrateNetworkAcl(ctx, acl); err != nil {
		return nil, err
	}
	return acl, nil
}

// ListNetworkAcls returns network ACLs optionally filtered by ID or VPC.
func (s *SQLiteStore) ListNetworkAcls(ctx context.Context, networkAclIDs, vpcIDs []string) ([]StoredEC2NetworkAcl, error) {
	query := `SELECT ` + networkAclSelectCols + ` FROM ec2_network_acls`
	var clauses []string
	var args []any
	if len(networkAclIDs) > 0 {
		ph := make([]string, len(networkAclIDs))
		for i, id := range networkAclIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "network_acl_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(vpcIDs) > 0 {
		ph := make([]string, len(vpcIDs))
		for i, id := range vpcIDs {
			ph[i] = "?"
			args = append(args, id)
		}
		clauses = append(clauses, "vpc_id IN ("+strings.Join(ph, ",")+")")
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY network_acl_id"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredEC2NetworkAcl
	for rows.Next() {
		acl, err := scanNetworkAcl(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *acl)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if err := s.hydrateNetworkAcl(ctx, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// DeleteNetworkAcl removes a custom network ACL with no subnet associations.
func (s *SQLiteStore) DeleteNetworkAcl(ctx context.Context, networkAclID string) error {
	acl, err := s.GetNetworkAcl(ctx, networkAclID)
	if err != nil {
		return err
	}
	if acl.IsDefault {
		return ErrEC2InvalidParameter
	}
	if len(acl.Associations) > 0 {
		return ErrEC2DependencyViolation
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM ec2_network_acl_entries WHERE network_acl_id = ?`, networkAclID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM ec2_network_acls WHERE network_acl_id = ?`, networkAclID); err != nil {
		return err
	}
	return tx.Commit()
}

// PutNetworkAclEntry inserts or replaces a NACL rule.
func (s *SQLiteStore) PutNetworkAclEntry(ctx context.Context, entry StoredEC2NetworkAclEntry) error {
	if _, err := s.GetNetworkAcl(ctx, entry.NetworkAclID); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := putNetworkAclEntryTx(ctx, tx, entry); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteNetworkAclEntry removes a NACL rule.
func (s *SQLiteStore) DeleteNetworkAclEntry(ctx context.Context, networkAclID string, ruleNumber int, egress bool) error {
	if _, err := s.GetNetworkAcl(ctx, networkAclID); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `
DELETE FROM ec2_network_acl_entries WHERE network_acl_id = ? AND rule_number = ? AND is_egress = ?`,
		networkAclID, ruleNumber, boolToInt(egress))
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEC2InvalidParameter
	}
	return nil
}

// ReplaceNetworkAclAssociation moves a subnet association to another NACL and returns the new association ID.
func (s *SQLiteStore) ReplaceNetworkAclAssociation(ctx context.Context, associationID, networkAclID string) (string, error) {
	if _, err := s.GetNetworkAcl(ctx, networkAclID); err != nil {
		return "", err
	}
	var existing string
	if err := s.db.QueryRowContext(ctx, `
SELECT association_id FROM ec2_network_acl_associations WHERE association_id = ?`, associationID).Scan(&existing); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrEC2InvalidParameter
		}
		return "", err
	}
	newID, err := newStoredEC2ID("aclassoc-")
	if err != nil {
		return "", err
	}
	res, err := s.db.ExecContext(ctx, `
UPDATE ec2_network_acl_associations SET association_id = ?, network_acl_id = ? WHERE association_id = ?`,
		newID, networkAclID, associationID)
	if err != nil {
		return "", err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", ErrEC2InvalidParameter
	}
	return newID, nil
}

// PutResourceTags merges tags onto a known EC2 resource.
func (s *SQLiteStore) PutResourceTags(ctx context.Context, resourceID string, tags map[string]string) error {
	if len(tags) == 0 {
		return nil
	}
	table, err := ec2ResourceTable(resourceID)
	if err != nil {
		return err
	}
	row := s.db.QueryRowContext(ctx, fmt.Sprintf("SELECT tags_json FROM %s WHERE %s = ?", table.name, table.idCol), resourceID)
	var existing string
	if err := row.Scan(&existing); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrEC2InvalidParameter
		}
		return err
	}
	current, err := decodeTags(existing)
	if err != nil {
		return err
	}
	for k, v := range tags {
		current[k] = v
	}
	encoded, err := encodeTags(current)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, fmt.Sprintf("UPDATE %s SET tags_json = ? WHERE %s = ?", table.name, table.idCol), encoded, resourceID)
	return err
}

type ec2Table struct {
	name  string
	idCol string
}

func ec2ResourceTable(resourceID string) (ec2Table, error) {
	switch {
	case strings.HasPrefix(resourceID, "vpc-"):
		return ec2Table{"ec2_vpcs", "vpc_id"}, nil
	case strings.HasPrefix(resourceID, "subnet-"):
		return ec2Table{"ec2_subnets", "subnet_id"}, nil
	case strings.HasPrefix(resourceID, "sg-"):
		return ec2Table{"ec2_security_groups", "group_id"}, nil
	case strings.HasPrefix(resourceID, "igw-"):
		return ec2Table{"ec2_internet_gateways", "igw_id"}, nil
	case strings.HasPrefix(resourceID, "rtb-"):
		return ec2Table{"ec2_route_tables", "route_table_id"}, nil
	case strings.HasPrefix(resourceID, "vpce-"):
		return ec2Table{"ec2_vpc_endpoints", "vpc_endpoint_id"}, nil
	case strings.HasPrefix(resourceID, "eipalloc-"):
		return ec2Table{"ec2_addresses", "allocation_id"}, nil
	case strings.HasPrefix(resourceID, "nat-"):
		return ec2Table{"ec2_nat_gateways", "nat_gateway_id"}, nil
	case strings.HasPrefix(resourceID, "acl-"):
		return ec2Table{"ec2_network_acls", "network_acl_id"}, nil
	case strings.HasPrefix(resourceID, "i-"):
		return ec2Table{"ec2_instances", "instance_id"}, nil
	case strings.HasPrefix(resourceID, "vol-"):
		return ec2Table{"ec2_volumes", "volume_id"}, nil
	default:
		return ec2Table{}, ErrEC2InvalidParameter
	}
}

// ListResourceTags returns tags for the given resource IDs.
func (s *SQLiteStore) ListResourceTags(ctx context.Context, resourceIDs []string) (map[string]map[string]string, error) {
	out := make(map[string]map[string]string, len(resourceIDs))
	for _, id := range resourceIDs {
		table, err := ec2ResourceTable(id)
		if err != nil {
			continue
		}
		row := s.db.QueryRowContext(ctx, fmt.Sprintf("SELECT tags_json FROM %s WHERE %s = ?", table.name, table.idCol), id)
		var tagsJSON string
		if err := row.Scan(&tagsJSON); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return nil, err
		}
		tags, err := decodeTags(tagsJSON)
		if err != nil {
			return nil, err
		}
		out[id] = tags
	}
	return out, nil
}

// ClearEC2 removes all EC2 networking rows.
func (s *SQLiteStore) ClearEC2(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		`DELETE FROM ec2_autoscaling_groups`,
		`DELETE FROM ec2_launch_templates`,
		`DELETE FROM ec2_volumes`,
		`DELETE FROM ec2_key_pairs`,
		`DELETE FROM ec2_instances`,
		`DELETE FROM ec2_security_group_rules`,
		`DELETE FROM ec2_security_groups`,
		`DELETE FROM ec2_route_table_associations`,
		`DELETE FROM ec2_routes`,
		`DELETE FROM ec2_route_tables`,
		`DELETE FROM ec2_subnets`,
		`DELETE FROM ec2_internet_gateways`,
		`DELETE FROM ec2_vpc_endpoints`,
		`DELETE FROM ec2_network_acl_associations`,
		`DELETE FROM ec2_network_acl_entries`,
		`DELETE FROM ec2_network_acls`,
		`DELETE FROM ec2_nat_gateways`,
		`DELETE FROM ec2_addresses`,
		`DELETE FROM ec2_vpcs`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return tx.Commit()
}
