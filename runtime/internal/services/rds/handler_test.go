package rds

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/contracts"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testHandler(t *testing.T) (*Handler, *MockSidecar, *MockProxyForwarder) {
	t.Helper()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	mock := &MockSidecar{}
	proxyMock := &MockProxyForwarder{}
	h := NewHandler(store, "us-east-1", "123456789012", mock)
	h.Proxy = proxyMock
	return h, mock, proxyMock
}

func TestRDSSubnetGroupLifecycle(t *testing.T) {
	t.Parallel()
	h, _, _ := testHandler(t)
	op := contracts.Operation{Name: "CreateDBSubnetGroup", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(`{
		"DBSubnetGroupName":"demoapp-db-subnet",
		"DBSubnetGroupDescription":"test",
		"SubnetIds":["subnet-abc","subnet-def"]
	}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateDBSubnetGroup status=%d body=%s", rec.Code, rec.Body.String())
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeDBSubnetGroups", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(descRec, descOp, []byte(`{"DBSubnetGroupName":"demoapp-db-subnet"}`))
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeDBSubnetGroups status=%d body=%s", descRec.Code, descRec.Body.String())
	}
	var desc struct {
		DBSubnetGroups []struct {
			DBSubnetGroupName string `json:"DBSubnetGroupName"`
		} `json:"DBSubnetGroups"`
	}
	if err := json.Unmarshal(descRec.Body.Bytes(), &desc); err != nil {
		t.Fatalf("decode describe subnet groups: %v", err)
	}
	if len(desc.DBSubnetGroups) != 1 || desc.DBSubnetGroups[0].DBSubnetGroupName != "demoapp-db-subnet" {
		t.Fatalf("unexpected describe: %+v", desc)
	}

	delRec := httptest.NewRecorder()
	delOp := contracts.Operation{Name: "DeleteDBSubnetGroup", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(delRec, delOp, []byte(`{"DBSubnetGroupName":"demoapp-db-subnet"}`))
	if delRec.Code != http.StatusOK {
		t.Fatalf("DeleteDBSubnetGroup status=%d body=%s", delRec.Code, delRec.Body.String())
	}
}

func TestRDSModifyDBSubnetGroup(t *testing.T) {
	t.Parallel()
	h, _, _ := testHandler(t)
	json11 := contracts.JSONProtocol11

	create := httptest.NewRecorder()
	h.ServeOperation(create, contracts.Operation{Name: "CreateDBSubnetGroup", Protocol: json11}, []byte(`{
		"DBSubnetGroupName":"demoapp-db-subnet",
		"DBSubnetGroupDescription":"initial",
		"SubnetIds":["subnet-a","subnet-b"]
	}`))
	if create.Code != http.StatusOK {
		t.Fatalf("CreateDBSubnetGroup status=%d body=%s", create.Code, create.Body.String())
	}

	mod := httptest.NewRecorder()
	h.ServeOperation(mod, contracts.Operation{Name: "ModifyDBSubnetGroup", Protocol: json11}, []byte(`{
		"DBSubnetGroupName":"demoapp-db-subnet",
		"DBSubnetGroupDescription":"updated",
		"SubnetIds":["subnet-a","subnet-c"]
	}`))
	if mod.Code != http.StatusOK {
		t.Fatalf("ModifyDBSubnetGroup status=%d body=%s", mod.Code, mod.Body.String())
	}

	desc := httptest.NewRecorder()
	h.ServeOperation(desc, contracts.Operation{Name: "DescribeDBSubnetGroups", Protocol: json11}, []byte(`{
		"DBSubnetGroupName":"demoapp-db-subnet"
	}`))
	if desc.Code != http.StatusOK {
		t.Fatalf("DescribeDBSubnetGroups status=%d body=%s", desc.Code, desc.Body.String())
	}
	var out struct {
		DBSubnetGroups []struct {
			DBSubnetGroupDescription string `json:"DBSubnetGroupDescription"`
			Subnets                  []struct {
				SubnetIdentifier string `json:"SubnetIdentifier"`
			} `json:"Subnets"`
		} `json:"DBSubnetGroups"`
	}
	if err := json.Unmarshal(desc.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode describe: %v", err)
	}
	if len(out.DBSubnetGroups) != 1 {
		t.Fatalf("expected 1 group, got %+v", out)
	}
	g := out.DBSubnetGroups[0]
	if g.DBSubnetGroupDescription != "updated" {
		t.Fatalf("description=%q want updated", g.DBSubnetGroupDescription)
	}
	if len(g.Subnets) != 2 || g.Subnets[0].SubnetIdentifier != "subnet-a" || g.Subnets[1].SubnetIdentifier != "subnet-c" {
		t.Fatalf("unexpected subnets: %+v", g.Subnets)
	}

	missing := httptest.NewRecorder()
	h.ServeOperation(missing, contracts.Operation{Name: "ModifyDBSubnetGroup", Protocol: json11}, []byte(`{
		"DBSubnetGroupName":"missing-group",
		"SubnetIds":["subnet-x"]
	}`))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing group status=%d body=%s", missing.Code, missing.Body.String())
	}
}

func TestRDSParameterGroupLifecycle(t *testing.T) {
	t.Parallel()
	h, _, _ := testHandler(t)
	op := contracts.Operation{Name: "CreateDBParameterGroup", Protocol: contracts.JSONProtocol11}

	rec := httptest.NewRecorder()
	h.ServeOperation(rec, op, []byte(`{
		"DBParameterGroupName":"demoapp-postgres-params",
		"DBParameterGroupFamily":"postgres15",
		"Description":"demoapp"
	}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("CreateDBParameterGroup status=%d body=%s", rec.Code, rec.Body.String())
	}

	descRec := httptest.NewRecorder()
	descOp := contracts.Operation{Name: "DescribeDBParameterGroups", Protocol: contracts.JSONProtocol11}
	h.ServeOperation(descRec, descOp, []byte(`{"DBParameterGroupName":"demoapp-postgres-params"}`))
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeDBParameterGroups status=%d body=%s", descRec.Code, descRec.Body.String())
	}
}

func TestRDSModifyAndDescribeDBParameters(t *testing.T) {
	t.Parallel()
	h, _, _ := testHandler(t)
	json11 := contracts.JSONProtocol11

	create := httptest.NewRecorder()
	h.ServeOperation(create, contracts.Operation{Name: "CreateDBParameterGroup", Protocol: json11}, []byte(`{
		"DBParameterGroupName":"demoapp-postgres-params",
		"DBParameterGroupFamily":"postgres15",
		"Description":"demoapp"
	}`))
	if create.Code != http.StatusOK {
		t.Fatalf("CreateDBParameterGroup status=%d body=%s", create.Code, create.Body.String())
	}

	mod := httptest.NewRecorder()
	h.ServeOperation(mod, contracts.Operation{Name: "ModifyDBParameterGroup", Protocol: json11}, []byte(`{
		"DBParameterGroupName":"demoapp-postgres-params",
		"Parameters":[
			{"ParameterName":"shared_preload_libraries","ParameterValue":"pg_stat_statements","ApplyMethod":"pending-reboot"},
			{"ParameterName":"log_statement","ParameterValue":"ddl","ApplyMethod":"immediate"}
		]
	}`))
	if mod.Code != http.StatusOK {
		t.Fatalf("ModifyDBParameterGroup status=%d body=%s", mod.Code, mod.Body.String())
	}

	desc := httptest.NewRecorder()
	h.ServeOperation(desc, contracts.Operation{Name: "DescribeDBParameters", Protocol: json11}, []byte(`{
		"DBParameterGroupName":"demoapp-postgres-params",
		"Source":"user"
	}`))
	if desc.Code != http.StatusOK {
		t.Fatalf("DescribeDBParameters status=%d body=%s", desc.Code, desc.Body.String())
	}
	var out struct {
		Parameters []struct {
			ParameterName  string `json:"ParameterName"`
			ParameterValue string `json:"ParameterValue"`
			Source         string `json:"Source"`
			ApplyMethod    string `json:"ApplyMethod"`
		} `json:"Parameters"`
	}
	if err := json.Unmarshal(desc.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode describe: %v", err)
	}
	if len(out.Parameters) != 2 {
		t.Fatalf("expected 2 parameters, got %+v", out.Parameters)
	}
	byName := map[string]string{}
	for _, p := range out.Parameters {
		if p.Source != "user" {
			t.Fatalf("expected Source=user, got %+v", p)
		}
		byName[p.ParameterName] = p.ParameterValue
	}
	if byName["shared_preload_libraries"] != "pg_stat_statements" || byName["log_statement"] != "ddl" {
		t.Fatalf("unexpected parameters: %+v", out.Parameters)
	}

	merge := httptest.NewRecorder()
	h.ServeOperation(merge, contracts.Operation{Name: "ModifyDBParameterGroup", Protocol: json11}, []byte(`{
		"DBParameterGroupName":"demoapp-postgres-params",
		"Parameters":[{"ParameterName":"log_statement","ParameterValue":"all","ApplyMethod":"immediate"}]
	}`))
	if merge.Code != http.StatusOK {
		t.Fatalf("Modify merge status=%d body=%s", merge.Code, merge.Body.String())
	}

	desc2 := httptest.NewRecorder()
	h.ServeOperation(desc2, contracts.Operation{Name: "DescribeDBParameters", Protocol: json11}, []byte(`{
		"DBParameterGroupName":"demoapp-postgres-params",
		"Source":"user"
	}`))
	if err := json.Unmarshal(desc2.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode describe after merge: %v", err)
	}
	byName = map[string]string{}
	for _, p := range out.Parameters {
		byName[p.ParameterName] = p.ParameterValue
	}
	if byName["log_statement"] != "all" || byName["shared_preload_libraries"] != "pg_stat_statements" {
		t.Fatalf("merge did not upsert: %+v", out.Parameters)
	}

	sys := httptest.NewRecorder()
	h.ServeOperation(sys, contracts.Operation{Name: "DescribeDBParameters", Protocol: json11}, []byte(`{
		"DBParameterGroupName":"demoapp-postgres-params",
		"Source":"system"
	}`))
	if sys.Code != http.StatusOK {
		t.Fatalf("Describe Source=system status=%d body=%s", sys.Code, sys.Body.String())
	}
	if err := json.Unmarshal(sys.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode system: %v", err)
	}
	if len(out.Parameters) != 0 {
		t.Fatalf("expected no system catalog params, got %+v", out.Parameters)
	}

	missing := httptest.NewRecorder()
	h.ServeOperation(missing, contracts.Operation{Name: "ModifyDBParameterGroup", Protocol: json11}, []byte(`{
		"DBParameterGroupName":"missing-group",
		"Parameters":[{"ParameterName":"log_statement","ParameterValue":"ddl"}]
	}`))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing group status=%d body=%s", missing.Code, missing.Body.String())
	}
}

func TestRDSModifyDBInstanceSettings(t *testing.T) {
	t.Parallel()
	h, _, _ := testHandler(t)
	json11 := contracts.JSONProtocol11

	sub := httptest.NewRecorder()
	h.ServeOperation(sub, contracts.Operation{Name: "CreateDBSubnetGroup", Protocol: json11}, []byte(`{
		"DBSubnetGroupName":"demoapp-db-subnet",
		"SubnetIds":["subnet-1"]
	}`))
	if sub.Code != http.StatusOK {
		t.Fatalf("CreateDBSubnetGroup status=%d body=%s", sub.Code, sub.Body.String())
	}

	create := httptest.NewRecorder()
	h.ServeOperation(create, contracts.Operation{Name: "CreateDBInstance", Protocol: json11}, []byte(`{
		"DBInstanceIdentifier":"demoapp-dev",
		"Engine":"postgres",
		"AllocatedStorage":20,
		"MaxAllocatedStorage":20,
		"BackupRetentionPeriod":0,
		"PreferredBackupWindow":"03:00-04:00",
		"PreferredMaintenanceWindow":"mon:00:00-mon:01:00",
		"CopyTagsToSnapshot":true,
		"AutoMinorVersionUpgrade":true,
		"DeletionProtection":false,
		"MonitoringInterval":0,
		"EnableCloudwatchLogsExports":[],
		"PerformanceInsightsEnabled":false,
		"SkipFinalSnapshot":true,
		"MasterUsername":"demoapp",
		"MasterUserPassword":"secret"
	}`))
	if create.Code != http.StatusOK {
		t.Fatalf("CreateDBInstance status=%d body=%s", create.Code, create.Body.String())
	}

	mod := httptest.NewRecorder()
	h.ServeOperation(mod, contracts.Operation{Name: "ModifyDBInstance", Protocol: json11}, []byte(`{
		"DBInstanceIdentifier":"demoapp-dev",
		"BackupRetentionPeriod":7,
		"DeletionProtection":true,
		"CloudwatchLogsExportConfiguration":{"EnableLogTypes":["postgresql"]}
	}`))
	if mod.Code != http.StatusOK {
		t.Fatalf("ModifyDBInstance status=%d body=%s", mod.Code, mod.Body.String())
	}

	desc := httptest.NewRecorder()
	h.ServeOperation(desc, contracts.Operation{Name: "DescribeDBInstances", Protocol: json11}, []byte(`{"DBInstanceIdentifier":"demoapp-dev"}`))
	if desc.Code != http.StatusOK {
		t.Fatalf("DescribeDBInstances status=%d body=%s", desc.Code, desc.Body.String())
	}
	var out struct {
		DBInstances []struct {
			BackupRetentionPeriod        int      `json:"BackupRetentionPeriod"`
			DeletionProtection           bool     `json:"DeletionProtection"`
			MaxAllocatedStorage          int      `json:"MaxAllocatedStorage"`
			CopyTagsToSnapshot           bool     `json:"CopyTagsToSnapshot"`
			PreferredBackupWindow        string   `json:"PreferredBackupWindow"`
			EnabledCloudwatchLogsExports []string `json:"EnabledCloudwatchLogsExports"`
		} `json:"DBInstances"`
	}
	if err := json.Unmarshal(desc.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode describe: %v", err)
	}
	if len(out.DBInstances) != 1 {
		t.Fatalf("expected 1 instance, got %+v", out)
	}
	got := out.DBInstances[0]
	if got.BackupRetentionPeriod != 7 || !got.DeletionProtection || got.MaxAllocatedStorage != 20 ||
		!got.CopyTagsToSnapshot || got.PreferredBackupWindow != "03:00-04:00" ||
		len(got.EnabledCloudwatchLogsExports) != 1 || got.EnabledCloudwatchLogsExports[0] != "postgresql" {
		t.Fatalf("unexpected settings: %+v", got)
	}

	missing := httptest.NewRecorder()
	h.ServeOperation(missing, contracts.Operation{Name: "ModifyDBInstance", Protocol: json11}, []byte(`{
		"DBInstanceIdentifier":"missing-db",
		"BackupRetentionPeriod":1
	}`))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing instance status=%d body=%s", missing.Code, missing.Body.String())
	}
}

func TestRDSModifyDBProxySettings(t *testing.T) {
	t.Parallel()
	h, _, _ := testHandler(t)
	json11 := contracts.JSONProtocol11

	create := httptest.NewRecorder()
	h.ServeOperation(create, contracts.Operation{Name: "CreateDBProxy", Protocol: json11}, []byte(`{
		"DBProxyName":"demoapp-dev-proxy",
		"EngineFamily":"POSTGRESQL",
		"RoleArn":"arn:aws:iam::123456789012:role/demoapp-dev-rds-proxy-role",
		"VpcSubnetIds":["subnet-4","subnet-5"],
		"RequireTLS":true,
		"IdleClientTimeout":1800,
		"DebugLogging":false,
		"Auth":[{"AuthScheme":"SECRETS","SecretArn":"arn:aws:secretsmanager:us-east-1:123456789012:secret:demoapp-db","IAMAuth":"DISABLED"}]
	}`))
	if create.Code != http.StatusOK {
		t.Fatalf("CreateDBProxy status=%d body=%s", create.Code, create.Body.String())
	}

	mod := httptest.NewRecorder()
	h.ServeOperation(mod, contracts.Operation{Name: "ModifyDBProxy", Protocol: json11}, []byte(`{
		"DBProxyName":"demoapp-dev-proxy",
		"IdleClientTimeout":600,
		"DebugLogging":true
	}`))
	if mod.Code != http.StatusOK {
		t.Fatalf("ModifyDBProxy status=%d body=%s", mod.Code, mod.Body.String())
	}

	desc := httptest.NewRecorder()
	h.ServeOperation(desc, contracts.Operation{Name: "DescribeDBProxies", Protocol: json11}, []byte(`{"DBProxyName":"demoapp-dev-proxy"}`))
	if desc.Code != http.StatusOK {
		t.Fatalf("DescribeDBProxies status=%d body=%s", desc.Code, desc.Body.String())
	}
	var out struct {
		DBProxies []struct {
			IdleClientTimeout int  `json:"IdleClientTimeout"`
			DebugLogging      bool `json:"DebugLogging"`
			RequireTLS        bool `json:"RequireTLS"`
		} `json:"DBProxies"`
	}
	if err := json.Unmarshal(desc.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode describe: %v", err)
	}
	if len(out.DBProxies) != 1 || out.DBProxies[0].IdleClientTimeout != 600 || !out.DBProxies[0].DebugLogging || !out.DBProxies[0].RequireTLS {
		t.Fatalf("unexpected proxy settings: %+v", out)
	}

	poolMod := httptest.NewRecorder()
	h.ServeOperation(poolMod, contracts.Operation{Name: "ModifyDBProxyTargetGroup", Protocol: json11}, []byte(`{
		"DBProxyName":"demoapp-dev-proxy",
		"TargetGroupName":"default",
		"ConnectionPoolConfig":{"MaxConnectionsPercent":50,"MaxIdleConnectionsPercent":25,"ConnectionBorrowTimeout":120}
	}`))
	if poolMod.Code != http.StatusOK {
		t.Fatalf("ModifyDBProxyTargetGroup status=%d body=%s", poolMod.Code, poolMod.Body.String())
	}

	poolDesc := httptest.NewRecorder()
	h.ServeOperation(poolDesc, contracts.Operation{Name: "DescribeDBProxyTargetGroups", Protocol: json11}, []byte(`{"DBProxyName":"demoapp-dev-proxy"}`))
	if poolDesc.Code != http.StatusOK {
		t.Fatalf("DescribeDBProxyTargetGroups status=%d body=%s", poolDesc.Code, poolDesc.Body.String())
	}
	var groups struct {
		TargetGroups []struct {
			TargetGroupName      string `json:"TargetGroupName"`
			ConnectionPoolConfig struct {
				MaxConnectionsPercent     int `json:"MaxConnectionsPercent"`
				MaxIdleConnectionsPercent int `json:"MaxIdleConnectionsPercent"`
				ConnectionBorrowTimeout   int `json:"ConnectionBorrowTimeout"`
			} `json:"ConnectionPoolConfig"`
		} `json:"TargetGroups"`
	}
	if err := json.Unmarshal(poolDesc.Body.Bytes(), &groups); err != nil {
		t.Fatalf("decode target groups: %v", err)
	}
	if len(groups.TargetGroups) != 1 || groups.TargetGroups[0].TargetGroupName != "default" ||
		groups.TargetGroups[0].ConnectionPoolConfig.MaxConnectionsPercent != 50 ||
		groups.TargetGroups[0].ConnectionPoolConfig.MaxIdleConnectionsPercent != 25 {
		t.Fatalf("unexpected target group: %+v", groups)
	}

	reg := httptest.NewRecorder()
	h.ServeOperation(reg, contracts.Operation{Name: "RegisterDBProxyTargets", Protocol: json11}, []byte(`{
		"DBProxyName":"demoapp-dev-proxy",
		"TargetGroupName":"default",
		"DBInstanceIdentifiers":["demoapp-dev"]
	}`))
	if strings.Contains(reg.Body.String(), "Targets must contain at least one target") {
		t.Fatalf("RegisterDBProxyTargets ignored DBInstanceIdentifiers: %s", reg.Body.String())
	}

	listDesc := httptest.NewRecorder()
	h.ServeOperation(listDesc, contracts.Operation{Name: "DescribeDBProxies", Protocol: json11}, []byte(`{"DBProxyName":["demoapp-dev-proxy"]}`))
	if listDesc.Code != http.StatusOK || !strings.Contains(listDesc.Body.String(), "demoapp-dev-proxy") {
		t.Fatalf("DescribeDBProxies list name status=%d body=%s", listDesc.Code, listDesc.Body.String())
	}

	missing := httptest.NewRecorder()
	h.ServeOperation(missing, contracts.Operation{Name: "ModifyDBProxy", Protocol: json11}, []byte(`{
		"DBProxyName":"missing-proxy",
		"IdleClientTimeout":100
	}`))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing proxy status=%d body=%s", missing.Code, missing.Body.String())
	}
}

func TestRDSInstanceLifecycle(t *testing.T) {
	t.Parallel()
	h, mock, _ := testHandler(t)
	json11 := contracts.JSONProtocol11

	// Subnet + parameter groups required by the typical Terraform shape.
	subRec := httptest.NewRecorder()
	h.ServeOperation(subRec, contracts.Operation{Name: "CreateDBSubnetGroup", Protocol: json11}, []byte(`{
		"DBSubnetGroupName":"demoapp-db-subnet",
		"SubnetIds":["subnet-1"]
	}`))
	if subRec.Code != http.StatusOK {
		t.Fatalf("CreateDBSubnetGroup status=%d body=%s", subRec.Code, subRec.Body.String())
	}

	pgRec := httptest.NewRecorder()
	h.ServeOperation(pgRec, contracts.Operation{Name: "CreateDBParameterGroup", Protocol: json11}, []byte(`{
		"DBParameterGroupName":"demoapp-postgres-params",
		"DBParameterGroupFamily":"postgres15"
	}`))
	if pgRec.Code != http.StatusOK {
		t.Fatalf("CreateDBParameterGroup status=%d body=%s", pgRec.Code, pgRec.Body.String())
	}

	createRec := httptest.NewRecorder()
	h.ServeOperation(createRec, contracts.Operation{Name: "CreateDBInstance", Protocol: json11}, []byte(`{
		"DBInstanceIdentifier":"demoapp-dev",
		"Engine":"postgres",
		"EngineVersion":"15.13",
		"DBInstanceClass":"db.t3.micro",
		"AllocatedStorage":20,
		"StorageType":"gp3",
		"StorageEncrypted":true,
		"DBName":"demoapp",
		"MasterUsername":"demoapp",
		"MasterUserPassword":"secret",
		"DBSubnetGroupName":"demoapp-db-subnet",
		"VpcSecurityGroupIds":["sg-abc"],
		"DBParameterGroupName":"demoapp-postgres-params",
		"SkipFinalSnapshot":true
	}`))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateDBInstance status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	if len(mock.Started) != 1 {
		t.Fatalf("expected sidecar start, got %+v", mock.Started)
	}

	var created struct {
		DBInstance struct {
			DBInstanceArn        string `json:"DBInstanceArn"`
			DBInstanceIdentifier string `json:"DBInstanceIdentifier"`
			DbiResourceId        string `json:"DbiResourceId"`
			DBInstanceStatus     string `json:"DBInstanceStatus"`
			Endpoint             struct {
				Address string `json:"Address"`
				Port    int    `json:"Port"`
			} `json:"Endpoint"`
		} `json:"DBInstance"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create instance: %v", err)
	}
	if created.DBInstance.DBInstanceIdentifier != "demoapp-dev" ||
		created.DBInstance.DBInstanceArn == "" ||
		created.DBInstance.DbiResourceId == "" ||
		created.DBInstance.DBInstanceStatus != "available" ||
		created.DBInstance.Endpoint.Address == "" ||
		created.DBInstance.Endpoint.Port != 15432 {
		t.Fatalf("unexpected create response: %+v", created)
	}

	descRec := httptest.NewRecorder()
	h.ServeOperation(descRec, contracts.Operation{Name: "DescribeDBInstances", Protocol: json11}, []byte(`{"DBInstanceIdentifier":"demoapp-dev"}`))
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeDBInstances status=%d body=%s", descRec.Code, descRec.Body.String())
	}

	filterRec := httptest.NewRecorder()
	filterBody := []byte(`{"Filters":[{"Name":"dbi-resource-id","Values":["` + created.DBInstance.DbiResourceId + `"]}]}`)
	h.ServeOperation(filterRec, contracts.Operation{Name: "DescribeDBInstances", Protocol: json11}, filterBody)
	if filterRec.Code != http.StatusOK {
		t.Fatalf("DescribeDBInstances filter status=%d body=%s", filterRec.Code, filterRec.Body.String())
	}
	var filtered struct {
		DBInstances []struct {
			DBInstanceIdentifier string `json:"DBInstanceIdentifier"`
			DbiResourceId        string `json:"DbiResourceId"`
		} `json:"DBInstances"`
	}
	if err := json.Unmarshal(filterRec.Body.Bytes(), &filtered); err != nil {
		t.Fatalf("decode filter describe: %v", err)
	}
	if len(filtered.DBInstances) != 1 ||
		filtered.DBInstances[0].DBInstanceIdentifier != "demoapp-dev" ||
		filtered.DBInstances[0].DbiResourceId != created.DBInstance.DbiResourceId {
		t.Fatalf("unexpected filter describe: %+v", filtered)
	}

	delRec := httptest.NewRecorder()
	h.ServeOperation(delRec, contracts.Operation{Name: "DeleteDBInstance", Protocol: json11}, []byte(`{"DBInstanceIdentifier":"demoapp-dev","SkipFinalSnapshot":true}`))
	if delRec.Code != http.StatusOK {
		t.Fatalf("DeleteDBInstance status=%d body=%s", delRec.Code, delRec.Body.String())
	}
	if len(mock.Stopped) != 1 {
		t.Fatalf("expected sidecar stop, got %+v", mock.Stopped)
	}
}

func TestRDSProxyLifecycle(t *testing.T) {
	t.Parallel()
	h, sidecar, proxyMock := testHandler(t)
	json11 := contracts.JSONProtocol11

	subRec := httptest.NewRecorder()
	h.ServeOperation(subRec, contracts.Operation{Name: "CreateDBSubnetGroup", Protocol: json11}, []byte(`{
		"DBSubnetGroupName":"demoapp-db-subnet",
		"SubnetIds":["subnet-1"]
	}`))
	if subRec.Code != http.StatusOK {
		t.Fatalf("CreateDBSubnetGroup status=%d body=%s", subRec.Code, subRec.Body.String())
	}

	createInstRec := httptest.NewRecorder()
	h.ServeOperation(createInstRec, contracts.Operation{Name: "CreateDBInstance", Protocol: json11}, []byte(`{
		"DBInstanceIdentifier":"demoapp-dev",
		"Engine":"postgres",
		"MasterUsername":"demoapp",
		"MasterUserPassword":"secret",
		"DBSubnetGroupName":"demoapp-db-subnet"
	}`))
	if createInstRec.Code != http.StatusOK {
		t.Fatalf("CreateDBInstance status=%d body=%s", createInstRec.Code, createInstRec.Body.String())
	}
	if len(sidecar.Started) != 1 {
		t.Fatalf("expected instance sidecar start")
	}

	roleArn := "arn:aws:iam::123456789012:role/demoapp-dev-rds-proxy-role"
	secretArn := "arn:aws:secretsmanager:us-east-1:123456789012:secret:demoapp-db"
	createProxyRec := httptest.NewRecorder()
	h.ServeOperation(createProxyRec, contracts.Operation{Name: "CreateDBProxy", Protocol: json11}, []byte(`{
		"DBProxyName":"demoapp-dev-proxy",
		"EngineFamily":"POSTGRESQL",
		"RoleArn":"`+roleArn+`",
		"VpcSubnetIds":["subnet-4","subnet-5"],
		"VpcSecurityGroupIds":["sg-proxy"],
		"RequireTLS":true,
		"Auth":[{"AuthScheme":"SECRETS","SecretArn":"`+secretArn+`","IAMAuth":"DISABLED"}]
	}`))
	if createProxyRec.Code != http.StatusOK {
		t.Fatalf("CreateDBProxy status=%d body=%s", createProxyRec.Code, createProxyRec.Body.String())
	}
	var createProxy struct {
		DBProxy struct {
			Endpoint string `json:"Endpoint"`
		} `json:"DBProxy"`
	}
	if err := json.Unmarshal(createProxyRec.Body.Bytes(), &createProxy); err != nil {
		t.Fatalf("decode CreateDBProxy: %v", err)
	}
	if createProxy.DBProxy.Endpoint == "" || !strings.HasPrefix(createProxy.DBProxy.Endpoint, "127.0.0.1:") {
		t.Fatalf("CreateDBProxy expected local endpoint, got %q", createProxy.DBProxy.Endpoint)
	}

	registerRec := httptest.NewRecorder()
	h.ServeOperation(registerRec, contracts.Operation{Name: "RegisterDBProxyTargets", Protocol: json11}, []byte(`{
		"DBProxyName":"demoapp-dev-proxy",
		"TargetGroupName":"demoapp-dev-proxy/default",
		"Targets":[{"DBInstanceIdentifier":"demoapp-dev","Port":5432,"Type":"RDS_INSTANCE"}]
	}`))
	if registerRec.Code != http.StatusOK {
		t.Fatalf("RegisterDBProxyTargets status=%d body=%s", registerRec.Code, registerRec.Body.String())
	}
	if len(proxyMock.Started) != 1 {
		t.Fatalf("expected proxy relay start, got %+v", proxyMock.Started)
	}
	if proxyMock.Started[0].TargetPort != 15432 {
		t.Fatalf("unexpected relay target port: %+v", proxyMock.Started[0])
	}

	targetsRec := httptest.NewRecorder()
	h.ServeOperation(targetsRec, contracts.Operation{Name: "DescribeDBProxyTargets", Protocol: json11}, []byte(`{
		"DBProxyName":"demoapp-dev-proxy",
		"TargetGroupName":"default"
	}`))
	if targetsRec.Code != http.StatusOK || !strings.Contains(targetsRec.Body.String(), `"Type":"RDS_INSTANCE"`) {
		t.Fatalf("DescribeDBProxyTargets status=%d body=%s", targetsRec.Code, targetsRec.Body.String())
	}

	descRec := httptest.NewRecorder()
	h.ServeOperation(descRec, contracts.Operation{Name: "DescribeDBProxies", Protocol: json11}, []byte(`{"DBProxyName":"demoapp-dev-proxy"}`))
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeDBProxies status=%d body=%s", descRec.Code, descRec.Body.String())
	}
	var desc struct {
		DBProxies []struct {
			Endpoint string `json:"Endpoint"`
			Status   string `json:"Status"`
		} `json:"DBProxies"`
	}
	if err := json.Unmarshal(descRec.Body.Bytes(), &desc); err != nil {
		t.Fatalf("decode describe proxies: %v", err)
	}
	if len(desc.DBProxies) != 1 || desc.DBProxies[0].Endpoint != createProxy.DBProxy.Endpoint || desc.DBProxies[0].Status != "available" {
		t.Fatalf("unexpected describe proxies: %+v", desc)
	}

	modRec := httptest.NewRecorder()
	h.ServeOperation(modRec, contracts.Operation{Name: "ModifyDBProxyTargetGroup", Protocol: json11}, []byte(`{
		"DBProxyName":"demoapp-dev-proxy",
		"TargetGroupName":"demoapp-dev-proxy/default"
	}`))
	if modRec.Code != http.StatusOK {
		t.Fatalf("ModifyDBProxyTargetGroup status=%d body=%s", modRec.Code, modRec.Body.String())
	}

	deregRec := httptest.NewRecorder()
	h.ServeOperation(deregRec, contracts.Operation{Name: "DeregisterDBProxyTargets", Protocol: json11}, []byte(`{
		"DBProxyName":"demoapp-dev-proxy",
		"TargetGroupName":"demoapp-dev-proxy/default",
		"Targets":[{"DBInstanceIdentifier":"demoapp-dev"}]
	}`))
	if deregRec.Code != http.StatusOK {
		t.Fatalf("DeregisterDBProxyTargets status=%d body=%s", deregRec.Code, deregRec.Body.String())
	}

	delProxyRec := httptest.NewRecorder()
	h.ServeOperation(delProxyRec, contracts.Operation{Name: "DeleteDBProxy", Protocol: json11}, []byte(`{"DBProxyName":"demoapp-dev-proxy"}`))
	if delProxyRec.Code != http.StatusOK {
		t.Fatalf("DeleteDBProxy status=%d body=%s", delProxyRec.Code, delProxyRec.Body.String())
	}
	if len(proxyMock.Stopped) < 1 || proxyMock.Stopped[len(proxyMock.Stopped)-1] != "demoapp-dev-proxy" {
		t.Fatalf("expected proxy relay stop, got %+v", proxyMock.Stopped)
	}
}

// TestPostgresMinTerraformDestroyGreenPath mirrors RDS destroy order for
// examples/terraform/rds/postgres-min/.
func TestPostgresMinTerraformDestroyGreenPath(t *testing.T) {
	t.Parallel()
	h, mock, _ := testHandler(t)
	json11 := contracts.JSONProtocol11

	subName := "demoapp-dev-db-subnet-group"
	pgName := "demoapp-dev-postgres-params"
	instID := "demoapp-dev"

	h.ServeOperation(httptest.NewRecorder(), contracts.Operation{Name: "CreateDBSubnetGroup", Protocol: json11}, []byte(`{
		"DBSubnetGroupName":"`+subName+`",
		"DBSubnetGroupDescription":"postgres-min",
		"SubnetIds":["subnet-1","subnet-2"]
	}`))

	h.ServeOperation(httptest.NewRecorder(), contracts.Operation{Name: "CreateDBParameterGroup", Protocol: json11}, []byte(`{
		"DBParameterGroupName":"`+pgName+`",
		"DBParameterGroupFamily":"postgres15",
		"Description":"postgres-min"
	}`))

	createRec := httptest.NewRecorder()
	h.ServeOperation(createRec, contracts.Operation{Name: "CreateDBInstance", Protocol: json11}, []byte(`{
		"DBInstanceIdentifier":"`+instID+`",
		"Engine":"postgres",
		"EngineVersion":"15.13",
		"DBInstanceClass":"db.t3.micro",
		"AllocatedStorage":20,
		"StorageType":"gp3",
		"StorageEncrypted":true,
		"DBName":"demoapp",
		"MasterUsername":"demoapp",
		"MasterUserPassword":"secret",
		"DBSubnetGroupName":"`+subName+`",
		"VpcSecurityGroupIds":["sg-db"],
		"DBParameterGroupName":"`+pgName+`",
		"SkipFinalSnapshot":true
	}`))
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateDBInstance status=%d body=%s", createRec.Code, createRec.Body.String())
	}

	delInst := httptest.NewRecorder()
	h.ServeOperation(delInst, contracts.Operation{Name: "DeleteDBInstance", Protocol: json11}, []byte(`{"DBInstanceIdentifier":"`+instID+`","SkipFinalSnapshot":true}`))
	if delInst.Code != http.StatusOK {
		t.Fatalf("DeleteDBInstance status=%d body=%s", delInst.Code, delInst.Body.String())
	}
	if len(mock.Stopped) != 1 {
		t.Fatalf("expected sidecar stop, got %+v", mock.Stopped)
	}

	delPG := httptest.NewRecorder()
	h.ServeOperation(delPG, contracts.Operation{Name: "DeleteDBParameterGroup", Protocol: json11}, []byte(`{"DBParameterGroupName":"`+pgName+`"}`))
	if delPG.Code != http.StatusOK {
		t.Fatalf("DeleteDBParameterGroup status=%d body=%s", delPG.Code, delPG.Body.String())
	}

	delSub := httptest.NewRecorder()
	h.ServeOperation(delSub, contracts.Operation{Name: "DeleteDBSubnetGroup", Protocol: json11}, []byte(`{"DBSubnetGroupName":"`+subName+`"}`))
	if delSub.Code != http.StatusOK {
		t.Fatalf("DeleteDBSubnetGroup status=%d body=%s", delSub.Code, delSub.Body.String())
	}
}
