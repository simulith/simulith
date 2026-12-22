package rds

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/protocol/awserrors"
	"github.com/simulith/simulith/runtime/internal/state"
)

// ServeOperation dispatches RDS JSON operations.
func (h *Handler) ServeOperation(w http.ResponseWriter, op contracts.Operation, body []byte) bool {
	switch op.Name {
	case "CreateDBSubnetGroup":
		h.createDBSubnetGroup(w, op, body)
		return true
	case "DescribeDBSubnetGroups":
		h.describeDBSubnetGroups(w, op, body)
		return true
	case "DeleteDBSubnetGroup":
		h.deleteDBSubnetGroup(w, op, body)
		return true
	case "ModifyDBSubnetGroup":
		h.modifyDBSubnetGroup(w, op, body)
		return true
	case "CreateDBParameterGroup":
		h.createDBParameterGroup(w, op, body)
		return true
	case "DescribeDBParameterGroups":
		h.describeDBParameterGroups(w, op, body)
		return true
	case "DeleteDBParameterGroup":
		h.deleteDBParameterGroup(w, op, body)
		return true
	case "ModifyDBParameterGroup":
		h.modifyDBParameterGroup(w, op, body)
		return true
	case "DescribeDBParameters":
		h.describeDBParameters(w, op, body)
		return true
	case "CreateDBInstance":
		h.createDBInstance(w, op, body)
		return true
	case "ModifyDBInstance":
		h.modifyDBInstance(w, op, body)
		return true
	case "DescribeDBInstances":
		h.describeDBInstances(w, op, body)
		return true
	case "DeleteDBInstance":
		h.deleteDBInstance(w, op, body)
		return true
	case "CreateDBProxy":
		h.createDBProxy(w, op, body)
		return true
	case "ModifyDBProxy":
		h.modifyDBProxy(w, op, body)
		return true
	case "DescribeDBProxies":
		h.describeDBProxies(w, op, body)
		return true
	case "DeleteDBProxy":
		h.deleteDBProxy(w, op, body)
		return true
	case "RegisterDBProxyTargets":
		h.registerDBProxyTargets(w, op, body)
		return true
	case "DescribeDBProxyTargets":
		h.describeDBProxyTargets(w, op, body)
		return true
	case "DeregisterDBProxyTargets":
		h.deregisterDBProxyTargets(w, op, body)
		return true
	case "ModifyDBProxyTargetGroup":
		h.modifyDBProxyTargetGroup(w, op, body)
		return true
	case "DescribeDBProxyTargetGroups":
		h.describeDBProxyTargetGroups(w, op, body)
		return true
	case "ListTagsForResource":
		h.listTagsForResource(w, op, body)
		return true
	case "AddTagsToResource":
		h.addTagsToResource(w, op, body)
		return true
	case "RemoveTagsFromResource":
		h.removeTagsFromResource(w, op, body)
		return true
	default:
		writeServiceError(w, op.Protocol, awserrors.Validation("Unsupported operation: "+op.Name))
		return true
	}
}

type createDBSubnetGroupRequest struct {
	DBSubnetGroupName        string   `json:"DBSubnetGroupName"`
	DBSubnetGroupDescription string   `json:"DBSubnetGroupDescription"`
	SubnetIds                []string `json:"SubnetIds"`
}

type describeDBSubnetGroupsRequest struct {
	DBSubnetGroupName string `json:"DBSubnetGroupName"`
}

type deleteDBSubnetGroupRequest struct {
	DBSubnetGroupName string `json:"DBSubnetGroupName"`
}

type modifyDBSubnetGroupRequest struct {
	DBSubnetGroupName        string   `json:"DBSubnetGroupName"`
	DBSubnetGroupDescription string   `json:"DBSubnetGroupDescription"`
	SubnetIds                []string `json:"SubnetIds"`
}

type createDBParameterGroupRequest struct {
	DBParameterGroupName   string `json:"DBParameterGroupName"`
	DBParameterGroupFamily string `json:"DBParameterGroupFamily"`
	Description            string `json:"Description"`
}

type describeDBParameterGroupsRequest struct {
	DBParameterGroupName string `json:"DBParameterGroupName"`
}

type deleteDBParameterGroupRequest struct {
	DBParameterGroupName string `json:"DBParameterGroupName"`
}

type rdsParameterInput struct {
	ParameterName  string `json:"ParameterName"`
	ParameterValue string `json:"ParameterValue"`
	ApplyMethod    string `json:"ApplyMethod"`
}

type modifyDBParameterGroupRequest struct {
	DBParameterGroupName string              `json:"DBParameterGroupName"`
	Parameters           []rdsParameterInput `json:"Parameters"`
}

type describeDBParametersRequest struct {
	DBParameterGroupName string `json:"DBParameterGroupName"`
	Source               string `json:"Source"`
}

type createDBInstanceRequest struct {
	DBInstanceIdentifier        string   `json:"DBInstanceIdentifier"`
	Engine                      string   `json:"Engine"`
	EngineVersion               string   `json:"EngineVersion"`
	DBInstanceClass             string   `json:"DBInstanceClass"`
	AllocatedStorage            *int     `json:"AllocatedStorage"`
	MaxAllocatedStorage         *int     `json:"MaxAllocatedStorage"`
	StorageType                 string   `json:"StorageType"`
	StorageEncrypted            *bool    `json:"StorageEncrypted"`
	DBName                      string   `json:"DBName"`
	MasterUsername              string   `json:"MasterUsername"`
	MasterUserPassword          string   `json:"MasterUserPassword"`
	Port                        *int     `json:"Port"`
	DBSubnetGroupName           string   `json:"DBSubnetGroupName"`
	VpcSecurityGroupIds         []string `json:"VpcSecurityGroupIds"`
	DBParameterGroupName        string   `json:"DBParameterGroupName"`
	PubliclyAccessible          *bool    `json:"PubliclyAccessible"`
	SkipFinalSnapshot           *bool    `json:"SkipFinalSnapshot"`
	BackupRetentionPeriod       *int     `json:"BackupRetentionPeriod"`
	PreferredBackupWindow       string   `json:"PreferredBackupWindow"`
	PreferredMaintenanceWindow  string   `json:"PreferredMaintenanceWindow"`
	CopyTagsToSnapshot          *bool    `json:"CopyTagsToSnapshot"`
	AutoMinorVersionUpgrade     *bool    `json:"AutoMinorVersionUpgrade"`
	AllowMajorVersionUpgrade    *bool    `json:"AllowMajorVersionUpgrade"`
	DeletionProtection          *bool    `json:"DeletionProtection"`
	MonitoringInterval          *int     `json:"MonitoringInterval"`
	EnableCloudwatchLogsExports []string `json:"EnableCloudwatchLogsExports"`
	PerformanceInsightsEnabled  *bool    `json:"PerformanceInsightsEnabled"`
}

type cloudwatchLogsExportConfig struct {
	EnableLogTypes  []string `json:"EnableLogTypes"`
	DisableLogTypes []string `json:"DisableLogTypes"`
}

type modifyDBInstanceRequest struct {
	DBInstanceIdentifier              string                      `json:"DBInstanceIdentifier"`
	AllocatedStorage                  *int                        `json:"AllocatedStorage"`
	MaxAllocatedStorage               *int                        `json:"MaxAllocatedStorage"`
	DBInstanceClass                   string                      `json:"DBInstanceClass"`
	EngineVersion                     string                      `json:"EngineVersion"`
	StorageType                       string                      `json:"StorageType"`
	VpcSecurityGroupIds               []string                    `json:"VpcSecurityGroupIds"`
	DBParameterGroupName              string                      `json:"DBParameterGroupName"`
	PubliclyAccessible                *bool                       `json:"PubliclyAccessible"`
	BackupRetentionPeriod             *int                        `json:"BackupRetentionPeriod"`
	PreferredBackupWindow             string                      `json:"PreferredBackupWindow"`
	PreferredMaintenanceWindow        string                      `json:"PreferredMaintenanceWindow"`
	CopyTagsToSnapshot                *bool                       `json:"CopyTagsToSnapshot"`
	AutoMinorVersionUpgrade           *bool                       `json:"AutoMinorVersionUpgrade"`
	AllowMajorVersionUpgrade          *bool                       `json:"AllowMajorVersionUpgrade"`
	DeletionProtection                *bool                       `json:"DeletionProtection"`
	MonitoringInterval                *int                        `json:"MonitoringInterval"`
	CloudwatchLogsExportConfiguration *cloudwatchLogsExportConfig `json:"CloudwatchLogsExportConfiguration"`
	EnableCloudwatchLogsExports       []string                    `json:"EnableCloudwatchLogsExports"`
	PerformanceInsightsEnabled        *bool                       `json:"PerformanceInsightsEnabled"`
	ApplyImmediately                  *bool                       `json:"ApplyImmediately"`
}

type rdsFilter struct {
	Name   string   `json:"Name"`
	Values []string `json:"Values"`
}

type describeDBInstancesRequest struct {
	DBInstanceIdentifier string      `json:"DBInstanceIdentifier"`
	Filters              []rdsFilter `json:"Filters"`
}

type deleteDBInstanceRequest struct {
	DBInstanceIdentifier string `json:"DBInstanceIdentifier"`
	SkipFinalSnapshot    *bool  `json:"SkipFinalSnapshot"`
}

func (h *Handler) createDBSubnetGroup(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req createDBSubnetGroupRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.DBSubnetGroupName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBSubnetGroupName is required"))
		return
	}
	if len(req.SubnetIds) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("SubnetIds must contain at least one subnet"))
		return
	}

	ctx := context.Background()
	if _, err := h.Store.GetSubnetGroup(ctx, name); err == nil {
		writeServiceError(w, op.Protocol, dbSubnetGroupAlreadyExists(name))
		return
	} else if !errors.Is(err, state.ErrRDSSubnetGroupNotFound) {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load subnet group"))
		return
	}

	now := time.Now().UTC().Format(time.RFC3339)
	g := state.StoredRDSSubnetGroup{
		Name:        name,
		Description: strings.TrimSpace(req.DBSubnetGroupDescription),
		SubnetIDs:   req.SubnetIds,
		ARN:         subnetGroupARN(h.Region, h.AccountID, name),
		CreatedAt:   now,
	}
	if err := h.Store.CreateSubnetGroup(ctx, g); err != nil {
		if errors.Is(err, state.ErrRDSSubnetGroupExists) {
			writeServiceError(w, op.Protocol, dbSubnetGroupAlreadyExists(name))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store subnet group"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"DBSubnetGroup": subnetGroupToMap(g),
	})
}

func (h *Handler) describeDBSubnetGroups(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req describeDBSubnetGroupsRequest
	_ = json.Unmarshal(body, &req)
	var names []string
	if n := strings.TrimSpace(req.DBSubnetGroupName); n != "" {
		names = []string{n}
	}
	groups, err := h.Store.ListSubnetGroups(context.Background(), names)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list subnet groups"))
		return
	}
	list := make([]map[string]any, 0, len(groups))
	for _, g := range groups {
		list = append(list, subnetGroupToMap(g))
	}
	writeJSON(w, op.Protocol, map[string]any{"DBSubnetGroups": list})
}

func (h *Handler) deleteDBSubnetGroup(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req deleteDBSubnetGroupRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.DBSubnetGroupName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBSubnetGroupName is required"))
		return
	}
	ctx := context.Background()
	if err := h.Store.DeleteSubnetGroup(ctx, name); err != nil {
		if errors.Is(err, state.ErrRDSSubnetGroupNotFound) {
			writeServiceError(w, op.Protocol, dbSubnetGroupNotFound(name))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation(err.Error()))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) modifyDBSubnetGroup(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req modifyDBSubnetGroupRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.DBSubnetGroupName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBSubnetGroupName is required"))
		return
	}
	updateDescription := req.DBSubnetGroupDescription != ""
	updateSubnets := req.SubnetIds != nil
	if !updateDescription && !updateSubnets {
		writeServiceError(w, op.Protocol, awserrors.Validation("At least one of DBSubnetGroupDescription or SubnetIds is required"))
		return
	}
	if updateSubnets && len(req.SubnetIds) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("SubnetIds must contain at least one subnet"))
		return
	}

	ctx := context.Background()
	if err := h.Store.UpdateSubnetGroup(ctx, name, strings.TrimSpace(req.DBSubnetGroupDescription), req.SubnetIds, updateDescription, updateSubnets); err != nil {
		if errors.Is(err, state.ErrRDSSubnetGroupNotFound) {
			writeServiceError(w, op.Protocol, dbSubnetGroupNotFound(name))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update subnet group"))
		return
	}
	group, err := h.Store.GetSubnetGroup(ctx, name)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load subnet group"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"DBSubnetGroup": subnetGroupToMap(*group),
	})
}

func (h *Handler) createDBParameterGroup(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req createDBParameterGroupRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.DBParameterGroupName)
	family := strings.TrimSpace(req.DBParameterGroupFamily)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBParameterGroupName is required"))
		return
	}
	if family == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBParameterGroupFamily is required"))
		return
	}

	ctx := context.Background()
	if _, err := h.Store.GetParameterGroup(ctx, name); err == nil {
		writeServiceError(w, op.Protocol, dbParameterGroupAlreadyExists(name))
		return
	} else if !errors.Is(err, state.ErrRDSParameterGroupNotFound) {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load parameter group"))
		return
	}

	now := time.Now().UTC().Format(time.RFC3339)
	g := state.StoredRDSParameterGroup{
		Name:        name,
		Family:      family,
		Description: strings.TrimSpace(req.Description),
		ARN:         parameterGroupARN(h.Region, h.AccountID, name),
		CreatedAt:   now,
	}
	if err := h.Store.CreateParameterGroup(ctx, g); err != nil {
		if errors.Is(err, state.ErrRDSParameterGroupExists) {
			writeServiceError(w, op.Protocol, dbParameterGroupAlreadyExists(name))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store parameter group"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"DBParameterGroup": parameterGroupToMap(g),
	})
}

func (h *Handler) describeDBParameterGroups(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req describeDBParameterGroupsRequest
	_ = json.Unmarshal(body, &req)
	var names []string
	if n := strings.TrimSpace(req.DBParameterGroupName); n != "" {
		names = []string{n}
	}
	groups, err := h.Store.ListParameterGroups(context.Background(), names)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list parameter groups"))
		return
	}
	list := make([]map[string]any, 0, len(groups))
	for _, g := range groups {
		list = append(list, parameterGroupToMap(g))
	}
	writeJSON(w, op.Protocol, map[string]any{"DBParameterGroups": list})
}

func (h *Handler) deleteDBParameterGroup(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req deleteDBParameterGroupRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.DBParameterGroupName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBParameterGroupName is required"))
		return
	}
	ctx := context.Background()
	if err := h.Store.DeleteParameterGroup(ctx, name); err != nil {
		if errors.Is(err, state.ErrRDSParameterGroupNotFound) {
			writeServiceError(w, op.Protocol, dbParameterGroupNotFound(name))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete parameter group"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) modifyDBParameterGroup(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req modifyDBParameterGroupRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.DBParameterGroupName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBParameterGroupName is required"))
		return
	}
	if len(req.Parameters) == 0 {
		writeServiceError(w, op.Protocol, awserrors.Validation("Parameters must contain at least one parameter"))
		return
	}

	ctx := context.Background()
	group, err := h.Store.GetParameterGroup(ctx, name)
	if err != nil {
		if errors.Is(err, state.ErrRDSParameterGroupNotFound) {
			writeServiceError(w, op.Protocol, dbParameterGroupNotFound(name))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load parameter group"))
		return
	}

	incoming := make([]state.StoredRDSParameter, 0, len(req.Parameters))
	for _, p := range req.Parameters {
		pname := strings.TrimSpace(p.ParameterName)
		if pname == "" {
			writeServiceError(w, op.Protocol, awserrors.Validation("ParameterName is required"))
			return
		}
		incoming = append(incoming, state.StoredRDSParameter{
			ParameterName:  pname,
			ParameterValue: p.ParameterValue,
			ApplyMethod:    strings.TrimSpace(p.ApplyMethod),
		})
	}
	merged := mergeRDSParameters(group.Parameters, incoming)
	if err := h.Store.UpdateParameterGroupParameters(ctx, name, merged); err != nil {
		if errors.Is(err, state.ErrRDSParameterGroupNotFound) {
			writeServiceError(w, op.Protocol, dbParameterGroupNotFound(name))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update parameter group"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"DBParameterGroupName": name,
	})
}

func (h *Handler) describeDBParameters(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req describeDBParametersRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	name := strings.TrimSpace(req.DBParameterGroupName)
	if name == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBParameterGroupName is required"))
		return
	}

	group, err := h.Store.GetParameterGroup(context.Background(), name)
	if err != nil {
		if errors.Is(err, state.ErrRDSParameterGroupNotFound) {
			writeServiceError(w, op.Protocol, dbParameterGroupNotFound(name))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load parameter group"))
		return
	}

	source := strings.ToLower(strings.TrimSpace(req.Source))
	includeUser := source == "" || source == "user" || source == "all"
	list := make([]map[string]any, 0)
	if includeUser {
		list = make([]map[string]any, 0, len(group.Parameters))
		for _, p := range group.Parameters {
			list = append(list, storedParameterToMap(p))
		}
	}

	writeJSON(w, op.Protocol, map[string]any{
		"Parameters": list,
	})
}

func (h *Handler) listTagsForResource(w http.ResponseWriter, op contracts.Operation, body []byte) {
	writeJSON(w, op.Protocol, map[string]any{
		"TagList": []any{},
	})
}

func (h *Handler) addTagsToResource(w http.ResponseWriter, op contracts.Operation, body []byte) {
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) removeTagsFromResource(w http.ResponseWriter, op contracts.Operation, body []byte) {
	writeJSON(w, op.Protocol, map[string]any{})
}

func (h *Handler) createDBInstance(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req createDBInstanceRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	id := strings.TrimSpace(req.DBInstanceIdentifier)
	engine := strings.ToLower(strings.TrimSpace(req.Engine))
	if id == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBInstanceIdentifier is required"))
		return
	}
	if engine == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Engine is required"))
		return
	}
	if engine != "postgres" {
		writeServiceError(w, op.Protocol, awserrors.Validation("Only postgres engine is supported locally"))
		return
	}

	ctx := context.Background()
	if _, err := h.Store.GetInstance(ctx, id); err == nil {
		writeServiceError(w, op.Protocol, dbInstanceAlreadyExists(id))
		return
	} else if !errors.Is(err, state.ErrRDSInstanceNotFound) {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load instance"))
		return
	}

	subnetGroup := strings.TrimSpace(req.DBSubnetGroupName)
	if subnetGroup != "" {
		if _, err := h.Store.GetSubnetGroup(ctx, subnetGroup); err != nil {
			if errors.Is(err, state.ErrRDSSubnetGroupNotFound) {
				writeServiceError(w, op.Protocol, dbSubnetGroupNotFound(subnetGroup))
				return
			}
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to load subnet group"))
			return
		}
	}

	paramGroup := strings.TrimSpace(req.DBParameterGroupName)
	if paramGroup != "" {
		if _, err := h.Store.GetParameterGroup(ctx, paramGroup); err != nil {
			if errors.Is(err, state.ErrRDSParameterGroupNotFound) {
				writeServiceError(w, op.Protocol, dbParameterGroupNotFound(paramGroup))
				return
			}
			writeServiceError(w, op.Protocol, awserrors.Validation("failed to load parameter group"))
			return
		}
	}

	resourceID, err := dbiResourceID()
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to generate resource id"))
		return
	}

	port := 5432
	if req.Port != nil && *req.Port > 0 {
		port = *req.Port
	}
	allocated := 20
	if req.AllocatedStorage != nil && *req.AllocatedStorage > 0 {
		allocated = *req.AllocatedStorage
	}
	storageType := strings.TrimSpace(req.StorageType)
	if storageType == "" {
		storageType = "gp3"
	}
	class := strings.TrimSpace(req.DBInstanceClass)
	if class == "" {
		class = "db.t3.micro"
	}
	engineVersion := strings.TrimSpace(req.EngineVersion)
	if engineVersion == "" {
		engineVersion = "15.13"
	}
	encrypted := req.StorageEncrypted != nil && *req.StorageEncrypted
	public := req.PubliclyAccessible != nil && *req.PubliclyAccessible
	skipFinal := req.SkipFinalSnapshot == nil || *req.SkipFinalSnapshot

	hostPort, containerName, err := h.Sidecar.Start(ctx, StartOptions{
		Identifier: id,
		DBName:     strings.TrimSpace(req.DBName),
		Username:   strings.TrimSpace(req.MasterUsername),
		Password:   req.MasterUserPassword,
		Port:       port,
	})
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to start postgres sidecar: "+err.Error()))
		return
	}

	now := time.Now().UTC().Format(time.RFC3339)
	autoMinor := true
	if req.AutoMinorVersionUpgrade != nil {
		autoMinor = *req.AutoMinorVersionUpgrade
	}
	inst := state.StoredRDSInstance{
		Identifier:                   id,
		ResourceID:                   resourceID,
		ARN:                          instanceARN(h.Region, h.AccountID, id),
		Engine:                       engine,
		EngineVersion:                engineVersion,
		InstanceClass:                class,
		AllocatedStorage:             allocated,
		StorageType:                  storageType,
		StorageEncrypted:             encrypted,
		DBName:                       strings.TrimSpace(req.DBName),
		MasterUsername:               strings.TrimSpace(req.MasterUsername),
		MasterPassword:               req.MasterUserPassword,
		Port:                         port,
		SubnetGroupName:              subnetGroup,
		VpcSecurityGroupIDs:          req.VpcSecurityGroupIds,
		ParameterGroupName:           paramGroup,
		PubliclyAccessible:           public,
		Status:                       "available",
		EndpointAddress:              "127.0.0.1",
		EndpointPort:                 hostPort,
		ContainerName:                containerName,
		HostPort:                     hostPort,
		SkipFinalSnapshot:            skipFinal,
		CreatedAt:                    now,
		AutoMinorVersionUpgrade:      autoMinor,
		EnabledCloudwatchLogsExports: append([]string{}, req.EnableCloudwatchLogsExports...),
	}
	applyCreateInstanceSettings(&inst, req)
	if err := h.Store.CreateInstance(ctx, inst); err != nil {
		_ = h.Sidecar.Stop(ctx, containerName)
		if errors.Is(err, state.ErrRDSInstanceAlreadyExists) {
			writeServiceError(w, op.Protocol, dbInstanceAlreadyExists(id))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to store instance"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"DBInstance": instanceToMap(inst),
	})
}

func (h *Handler) describeDBInstances(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req describeDBInstancesRequest
	_ = json.Unmarshal(body, &req)
	var ids []string
	if id := strings.TrimSpace(req.DBInstanceIdentifier); id != "" {
		ids = []string{id}
	}
	instances, err := h.Store.ListInstances(context.Background(), ids)
	if err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to list instances"))
		return
	}
	list := make([]map[string]any, 0, len(instances))
	for _, inst := range instances {
		if !instanceMatchesFilters(inst, req.Filters) {
			continue
		}
		list = append(list, instanceToMap(inst))
	}
	writeJSON(w, op.Protocol, map[string]any{"DBInstances": list})
}

func (h *Handler) modifyDBInstance(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req modifyDBInstanceRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	id := strings.TrimSpace(req.DBInstanceIdentifier)
	if id == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBInstanceIdentifier is required"))
		return
	}
	ctx := context.Background()
	inst, err := h.Store.GetInstance(ctx, id)
	if err != nil {
		if errors.Is(err, state.ErrRDSInstanceNotFound) {
			writeServiceError(w, op.Protocol, dbInstanceNotFound(id))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load instance"))
		return
	}
	applyModifyInstanceSettings(inst, req)
	if err := h.Store.UpdateInstance(ctx, *inst); err != nil {
		if errors.Is(err, state.ErrRDSInstanceNotFound) {
			writeServiceError(w, op.Protocol, dbInstanceNotFound(id))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to update instance"))
		return
	}
	writeJSON(w, op.Protocol, map[string]any{
		"DBInstance": instanceToMap(*inst),
	})
}

func instanceMatchesFilters(inst state.StoredRDSInstance, filters []rdsFilter) bool {
	for _, f := range filters {
		name := strings.ToLower(strings.TrimSpace(f.Name))
		if len(f.Values) == 0 {
			continue
		}
		switch name {
		case "dbi-resource-id":
			if !stringInFold(f.Values, inst.ResourceID) {
				return false
			}
		case "db-instance-id":
			if !stringInFold(f.Values, inst.Identifier) {
				return false
			}
		}
	}
	return true
}

func stringInFold(values []string, want string) bool {
	for _, v := range values {
		if strings.EqualFold(strings.TrimSpace(v), want) {
			return true
		}
	}
	return false
}

func (h *Handler) deleteDBInstance(w http.ResponseWriter, op contracts.Operation, body []byte) {
	var req deleteDBInstanceRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("invalid request body"))
		return
	}
	id := strings.TrimSpace(req.DBInstanceIdentifier)
	if id == "" {
		writeServiceError(w, op.Protocol, awserrors.Validation("DBInstanceIdentifier is required"))
		return
	}

	ctx := context.Background()
	inst, err := h.Store.GetInstance(ctx, id)
	if err != nil {
		if errors.Is(err, state.ErrRDSInstanceNotFound) {
			writeServiceError(w, op.Protocol, dbInstanceNotFound(id))
			return
		}
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to load instance"))
		return
	}

	if err := h.Sidecar.Stop(ctx, inst.ContainerName); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to stop postgres sidecar: "+err.Error()))
		return
	}
	if err := h.Store.DeleteInstance(ctx, id); err != nil {
		writeServiceError(w, op.Protocol, awserrors.Validation("failed to delete instance"))
		return
	}

	writeJSON(w, op.Protocol, map[string]any{
		"DBInstance": instanceToMap(*inst),
	})
}

func subnetGroupToMap(g state.StoredRDSSubnetGroup) map[string]any {
	subnets := make([]map[string]any, 0, len(g.SubnetIDs))
	for _, id := range g.SubnetIDs {
		subnets = append(subnets, map[string]any{
			"SubnetIdentifier":       id,
			"SubnetAvailabilityZone": map[string]any{"Name": "us-east-1a"},
			"SubnetStatus":           "Active",
		})
	}
	created, _ := time.Parse(time.RFC3339, g.CreatedAt)
	out := map[string]any{
		"DBSubnetGroupName":        g.Name,
		"DBSubnetGroupDescription": g.Description,
		"SubnetGroupStatus":        "Complete",
		"Subnets":                  subnets,
		"DBSubnetGroupArn":         g.ARN,
		"VpcId":                    "vpc-local",
	}
	if !created.IsZero() {
		out["SubnetGroupCreateTime"] = created.Format(time.RFC3339)
	}
	return out
}

func parameterGroupToMap(g state.StoredRDSParameterGroup) map[string]any {
	return map[string]any{
		"DBParameterGroupName":   g.Name,
		"DBParameterGroupFamily": g.Family,
		"Description":            g.Description,
		"DBParameterGroupArn":    g.ARN,
	}
}

func mergeRDSParameters(existing, incoming []state.StoredRDSParameter) []state.StoredRDSParameter {
	byName := make(map[string]state.StoredRDSParameter, len(existing)+len(incoming))
	for _, p := range existing {
		if n := strings.TrimSpace(p.ParameterName); n != "" {
			byName[n] = p
		}
	}
	for _, p := range incoming {
		method := strings.TrimSpace(p.ApplyMethod)
		if method == "" {
			method = "pending-reboot"
		}
		byName[p.ParameterName] = state.StoredRDSParameter{
			ParameterName:  p.ParameterName,
			ParameterValue: p.ParameterValue,
			ApplyMethod:    method,
		}
	}
	out := make([]state.StoredRDSParameter, 0, len(byName))
	for _, p := range byName {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ParameterName < out[j].ParameterName
	})
	return out
}

func storedParameterToMap(p state.StoredRDSParameter) map[string]any {
	applyType := "dynamic"
	if strings.EqualFold(p.ApplyMethod, "pending-reboot") {
		applyType = "static"
	}
	return map[string]any{
		"ParameterName":  p.ParameterName,
		"ParameterValue": p.ParameterValue,
		"Description":    "",
		"Source":         "user",
		"ApplyType":      applyType,
		"DataType":       "string",
		"IsModifiable":   true,
		"ApplyMethod":    p.ApplyMethod,
	}
}

func applyCreateInstanceSettings(inst *state.StoredRDSInstance, req createDBInstanceRequest) {
	if req.MaxAllocatedStorage != nil {
		inst.MaxAllocatedStorage = *req.MaxAllocatedStorage
	}
	if req.BackupRetentionPeriod != nil {
		inst.BackupRetentionPeriod = *req.BackupRetentionPeriod
	}
	inst.PreferredBackupWindow = strings.TrimSpace(req.PreferredBackupWindow)
	inst.PreferredMaintenanceWindow = strings.TrimSpace(req.PreferredMaintenanceWindow)
	if req.CopyTagsToSnapshot != nil {
		inst.CopyTagsToSnapshot = *req.CopyTagsToSnapshot
	}
	if req.AllowMajorVersionUpgrade != nil {
		inst.AllowMajorVersionUpgrade = *req.AllowMajorVersionUpgrade
	}
	if req.DeletionProtection != nil {
		inst.DeletionProtection = *req.DeletionProtection
	}
	if req.MonitoringInterval != nil {
		inst.MonitoringInterval = *req.MonitoringInterval
	}
	if req.PerformanceInsightsEnabled != nil {
		inst.PerformanceInsightsEnabled = *req.PerformanceInsightsEnabled
	}
}

func applyModifyInstanceSettings(inst *state.StoredRDSInstance, req modifyDBInstanceRequest) {
	if req.AllocatedStorage != nil && *req.AllocatedStorage > 0 {
		inst.AllocatedStorage = *req.AllocatedStorage
	}
	if req.MaxAllocatedStorage != nil {
		inst.MaxAllocatedStorage = *req.MaxAllocatedStorage
	}
	if class := strings.TrimSpace(req.DBInstanceClass); class != "" {
		inst.InstanceClass = class
	}
	if ver := strings.TrimSpace(req.EngineVersion); ver != "" {
		inst.EngineVersion = ver
	}
	if st := strings.TrimSpace(req.StorageType); st != "" {
		inst.StorageType = st
	}
	if len(req.VpcSecurityGroupIds) > 0 {
		inst.VpcSecurityGroupIDs = req.VpcSecurityGroupIds
	}
	if pg := strings.TrimSpace(req.DBParameterGroupName); pg != "" {
		inst.ParameterGroupName = pg
	}
	if req.PubliclyAccessible != nil {
		inst.PubliclyAccessible = *req.PubliclyAccessible
	}
	if req.BackupRetentionPeriod != nil {
		inst.BackupRetentionPeriod = *req.BackupRetentionPeriod
	}
	if w := strings.TrimSpace(req.PreferredBackupWindow); w != "" {
		inst.PreferredBackupWindow = w
	}
	if w := strings.TrimSpace(req.PreferredMaintenanceWindow); w != "" {
		inst.PreferredMaintenanceWindow = w
	}
	if req.CopyTagsToSnapshot != nil {
		inst.CopyTagsToSnapshot = *req.CopyTagsToSnapshot
	}
	if req.AutoMinorVersionUpgrade != nil {
		inst.AutoMinorVersionUpgrade = *req.AutoMinorVersionUpgrade
	}
	if req.AllowMajorVersionUpgrade != nil {
		inst.AllowMajorVersionUpgrade = *req.AllowMajorVersionUpgrade
	}
	if req.DeletionProtection != nil {
		inst.DeletionProtection = *req.DeletionProtection
	}
	if req.MonitoringInterval != nil {
		inst.MonitoringInterval = *req.MonitoringInterval
	}
	if req.PerformanceInsightsEnabled != nil {
		inst.PerformanceInsightsEnabled = *req.PerformanceInsightsEnabled
	}
	if len(req.EnableCloudwatchLogsExports) > 0 {
		inst.EnabledCloudwatchLogsExports = append([]string{}, req.EnableCloudwatchLogsExports...)
	}
	if req.CloudwatchLogsExportConfiguration != nil {
		inst.EnabledCloudwatchLogsExports = mergeCloudwatchLogTypes(
			inst.EnabledCloudwatchLogsExports,
			req.CloudwatchLogsExportConfiguration.EnableLogTypes,
			req.CloudwatchLogsExportConfiguration.DisableLogTypes,
		)
	}
}

func mergeCloudwatchLogTypes(existing, enable, disable []string) []string {
	set := map[string]struct{}{}
	for _, t := range existing {
		if n := strings.TrimSpace(t); n != "" {
			set[n] = struct{}{}
		}
	}
	for _, t := range enable {
		if n := strings.TrimSpace(t); n != "" {
			set[n] = struct{}{}
		}
	}
	for _, t := range disable {
		delete(set, strings.TrimSpace(t))
	}
	out := make([]string, 0, len(set))
	for t := range set {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func instanceToMap(inst state.StoredRDSInstance) map[string]any {
	created, _ := time.Parse(time.RFC3339, inst.CreatedAt)
	sgs := make([]map[string]any, 0, len(inst.VpcSecurityGroupIDs))
	for _, id := range inst.VpcSecurityGroupIDs {
		sgs = append(sgs, map[string]any{
			"VpcSecurityGroupId": id,
			"Status":             "active",
		})
	}
	logs := inst.EnabledCloudwatchLogsExports
	if logs == nil {
		logs = []string{}
	}
	out := map[string]any{
		"DBInstanceIdentifier": inst.Identifier,
		"DbiResourceId":        inst.ResourceID,
		"DBInstanceArn":        inst.ARN,
		"Engine":               inst.Engine,
		"EngineVersion":        inst.EngineVersion,
		"DBInstanceClass":      inst.InstanceClass,
		"AllocatedStorage":     inst.AllocatedStorage,
		"StorageType":          inst.StorageType,
		"StorageEncrypted":     inst.StorageEncrypted,
		"DBInstanceStatus":     inst.Status,
		"MasterUsername":       inst.MasterUsername,
		"Endpoint": map[string]any{
			"Address":      inst.EndpointAddress,
			"Port":         inst.EndpointPort,
			"HostedZoneId": "Z2R2ITUGPM61OS",
		},
		"DBSubnetGroup": map[string]any{
			"DBSubnetGroupName": inst.SubnetGroupName,
			"SubnetGroupStatus": "Complete",
		},
		"VpcSecurityGroups":            sgs,
		"PubliclyAccessible":           inst.PubliclyAccessible,
		"SkipFinalSnapshot":            inst.SkipFinalSnapshot,
		"MaxAllocatedStorage":          inst.MaxAllocatedStorage,
		"BackupRetentionPeriod":        inst.BackupRetentionPeriod,
		"CopyTagsToSnapshot":           inst.CopyTagsToSnapshot,
		"AutoMinorVersionUpgrade":      inst.AutoMinorVersionUpgrade,
		"DeletionProtection":           inst.DeletionProtection,
		"MonitoringInterval":           inst.MonitoringInterval,
		"PerformanceInsightsEnabled":   inst.PerformanceInsightsEnabled,
		"EnabledCloudwatchLogsExports": logs,
	}
	if inst.PreferredBackupWindow != "" {
		out["PreferredBackupWindow"] = inst.PreferredBackupWindow
	}
	if inst.PreferredMaintenanceWindow != "" {
		out["PreferredMaintenanceWindow"] = inst.PreferredMaintenanceWindow
	}
	if inst.DBName != "" {
		out["DBName"] = inst.DBName
	}
	if inst.ParameterGroupName != "" {
		out["DBParameterGroups"] = []map[string]any{{
			"DBParameterGroupName": inst.ParameterGroupName,
			"ParameterApplyStatus": "in-sync",
		}}
	}
	if !created.IsZero() {
		out["InstanceCreateTime"] = created.Format(time.RFC3339)
	}
	return out
}

func dbSubnetGroupAlreadyExists(name string) awserrors.Fault {
	return awserrors.ServiceFault(
		"DBSubnetGroupAlreadyExistsFault",
		fmt.Sprintf("The DB subnet group '%s' already exists.", name),
		http.StatusBadRequest,
		nil,
	)
}

func dbSubnetGroupNotFound(name string) awserrors.Fault {
	return awserrors.ServiceFault(
		"DBSubnetGroupNotFoundFault",
		fmt.Sprintf("DBSubnetGroup '%s' not found.", name),
		http.StatusNotFound,
		nil,
	)
}

func dbParameterGroupAlreadyExists(name string) awserrors.Fault {
	return awserrors.ServiceFault(
		"DBParameterGroupAlreadyExistsFault",
		fmt.Sprintf("Parameter group %s already exists", name),
		http.StatusBadRequest,
		nil,
	)
}

func dbParameterGroupNotFound(name string) awserrors.Fault {
	return awserrors.ServiceFault(
		"DBParameterGroupNotFoundFault",
		fmt.Sprintf("DBParameterGroup %s not found.", name),
		http.StatusNotFound,
		nil,
	)
}

func dbInstanceAlreadyExists(id string) awserrors.Fault {
	return awserrors.ServiceFault(
		"DBInstanceAlreadyExistsFault",
		fmt.Sprintf("DB instance already exists: %s", id),
		http.StatusBadRequest,
		nil,
	)
}

func dbInstanceNotFound(id string) awserrors.Fault {
	return awserrors.ServiceFault(
		"DBInstanceNotFoundFault",
		fmt.Sprintf("DBInstance %s not found.", id),
		http.StatusNotFound,
		nil,
	)
}

func writeJSON(w http.ResponseWriter, protocol contracts.JSONProtocol, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", protocol.MediaType())
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func writeServiceError(w http.ResponseWriter, protocol contracts.JSONProtocol, fault awserrors.Fault) {
	awserrors.Write(w, protocol, serviceNS, fault)
}
