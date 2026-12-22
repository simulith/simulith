package protocol

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/services/rds"
	"github.com/simulith/simulith/runtime/internal/state"
)

func TestRDSQuery_modifyAndDescribeParameters(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	queryH, err := NewAWSQueryHandler(slog.Default(), config.Auth{Region: "us-east-1"}, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("NewAWSQueryHandler: %v", err)
	}
	queryH.RDS = rds.NewHandler(store, "us-east-1", "123456789012", &rds.MockSidecar{})

	createBody := url.Values{
		"Action":                 {"CreateDBParameterGroup"},
		"Version":                {"2014-10-31"},
		"DBParameterGroupName":   {"demoapp-postgres-params"},
		"DBParameterGroupFamily": {"postgres15"},
		"Description":            {"demoapp"},
	}.Encode()
	createReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(createBody))
	createReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	createRec := httptest.NewRecorder()
	queryH.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateDBParameterGroup status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	if !strings.Contains(createRec.Body.String(), "demoapp-postgres-params") {
		t.Fatalf("create xml missing name: %s", createRec.Body.String())
	}

	modBody := url.Values{
		"Action":                                {"ModifyDBParameterGroup"},
		"Version":                               {"2014-10-31"},
		"DBParameterGroupName":                  {"demoapp-postgres-params"},
		"Parameters.Parameter.1.ParameterName":  {"shared_preload_libraries"},
		"Parameters.Parameter.1.ParameterValue": {"pg_stat_statements"},
		"Parameters.Parameter.1.ApplyMethod":    {"pending-reboot"},
		"Parameters.Parameter.2.ParameterName":  {"log_statement"},
		"Parameters.Parameter.2.ParameterValue": {"ddl"},
		"Parameters.Parameter.2.ApplyMethod":    {"immediate"},
	}.Encode()
	modReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(modBody))
	modReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	modRec := httptest.NewRecorder()
	queryH.ServeHTTP(modRec, modReq)
	if modRec.Code != http.StatusOK {
		t.Fatalf("ModifyDBParameterGroup status=%d body=%s", modRec.Code, modRec.Body.String())
	}

	descBody := url.Values{
		"Action":               {"DescribeDBParameters"},
		"Version":              {"2014-10-31"},
		"DBParameterGroupName": {"demoapp-postgres-params"},
		"Source":               {"user"},
	}.Encode()
	descReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(descBody))
	descReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	descRec := httptest.NewRecorder()
	queryH.ServeHTTP(descRec, descReq)
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeDBParameters status=%d body=%s", descRec.Code, descRec.Body.String())
	}
	xmlBody, _ := io.ReadAll(descRec.Body)
	got := string(xmlBody)
	if !strings.Contains(got, "<ParameterName>log_statement</ParameterName>") {
		t.Fatalf("describe xml missing log_statement: %s", got)
	}
	if !strings.Contains(got, "<ParameterValue>pg_stat_statements</ParameterValue>") {
		t.Fatalf("describe xml missing shared_preload_libraries value: %s", got)
	}
}

func TestRDSQuery_instanceCreateDescribe(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	queryH, err := NewAWSQueryHandler(slog.Default(), config.Auth{Region: "us-east-1"}, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("NewAWSQueryHandler: %v", err)
	}
	queryH.RDS = rds.NewHandler(store, "us-east-1", "123456789012", &rds.MockSidecar{NextHostPort: 15432})

	subnetBody := url.Values{
		"Action":                       {"CreateDBSubnetGroup"},
		"Version":                      {"2014-10-31"},
		"DBSubnetGroupName":            {"demoapp-db-subnet"},
		"DBSubnetGroupDescription":     {"test"},
		"SubnetIds.SubnetIdentifier.1": {"subnet-a"},
		"SubnetIds.SubnetIdentifier.2": {"subnet-b"},
	}.Encode()
	subnetReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(subnetBody))
	subnetReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	subnetRec := httptest.NewRecorder()
	queryH.ServeHTTP(subnetRec, subnetReq)
	if subnetRec.Code != http.StatusOK {
		t.Fatalf("CreateDBSubnetGroup status=%d body=%s", subnetRec.Code, subnetRec.Body.String())
	}

	createBody := url.Values{
		"Action":                       {"CreateDBInstance"},
		"Version":                      {"2014-10-31"},
		"DBInstanceIdentifier":         {"demoapp-dev"},
		"Engine":                       {"postgres"},
		"EngineVersion":                {"15.13"},
		"DBInstanceClass":              {"db.t3.micro"},
		"AllocatedStorage":             {"20"},
		"MasterUsername":               {"demoapp"},
		"MasterUserPassword":           {"secret"},
		"DBSubnetGroupName":            {"demoapp-db-subnet"},
		"DBName":                       {"demoapp"},
		"SkipFinalSnapshot":            {"true"},
		"StorageEncrypted":             {"true"},
		"VpcSecurityGroupIds.member.1": {"sg-abc"},
	}.Encode()
	createReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(createBody))
	createReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	createRec := httptest.NewRecorder()
	queryH.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateDBInstance status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	if !strings.Contains(createRec.Body.String(), "<DBInstanceIdentifier>demoapp-dev</DBInstanceIdentifier>") {
		t.Fatalf("create xml missing identifier: %s", createRec.Body.String())
	}

	descBody := url.Values{
		"Action":               {"DescribeDBInstances"},
		"Version":              {"2014-10-31"},
		"DBInstanceIdentifier": {"demoapp-dev"},
	}.Encode()
	descReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(descBody))
	descReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	descRec := httptest.NewRecorder()
	queryH.ServeHTTP(descRec, descReq)
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeDBInstances status=%d body=%s", descRec.Code, descRec.Body.String())
	}
	got := descRec.Body.String()
	if !strings.Contains(got, "<DBInstances>") || !strings.Contains(got, "<DBInstanceIdentifier>demoapp-dev</DBInstanceIdentifier>") {
		t.Fatalf("describe xml missing instance: %s", got)
	}

	resourceID := ""
	if i := strings.Index(createRec.Body.String(), "<DbiResourceId>"); i >= 0 {
		rest := createRec.Body.String()[i+len("<DbiResourceId>"):]
		if j := strings.Index(rest, "</DbiResourceId>"); j >= 0 {
			resourceID = rest[:j]
		}
	}
	if resourceID == "" {
		t.Fatalf("create xml missing DbiResourceId: %s", createRec.Body.String())
	}

	filterBody := url.Values{
		"Action":                           {"DescribeDBInstances"},
		"Version":                          {"2014-10-31"},
		"Filters.member.1.Name":            {"dbi-resource-id"},
		"Filters.member.1.Values.member.1": {resourceID},
	}.Encode()
	filterReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(filterBody))
	filterReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	filterRec := httptest.NewRecorder()
	queryH.ServeHTTP(filterRec, filterReq)
	if filterRec.Code != http.StatusOK {
		t.Fatalf("DescribeDBInstances filter status=%d body=%s", filterRec.Code, filterRec.Body.String())
	}
	filterXML := filterRec.Body.String()
	if !strings.Contains(filterXML, "<DBInstanceIdentifier>demoapp-dev</DBInstanceIdentifier>") ||
		!strings.Contains(filterXML, resourceID) {
		t.Fatalf("filter xml missing instance: %s", filterXML)
	}

	modBody := url.Values{
		"Action":                {"ModifyDBInstance"},
		"Version":               {"2014-10-31"},
		"DBInstanceIdentifier":  {"demoapp-dev"},
		"BackupRetentionPeriod": {"7"},
		"DeletionProtection":    {"true"},
		"PreferredBackupWindow": {"03:00-04:00"},
	}.Encode()
	modReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(modBody))
	modReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	modRec := httptest.NewRecorder()
	queryH.ServeHTTP(modRec, modReq)
	if modRec.Code != http.StatusOK {
		t.Fatalf("ModifyDBInstance status=%d body=%s", modRec.Code, modRec.Body.String())
	}

	descAfter := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(descBody))
	descAfter.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	afterRec := httptest.NewRecorder()
	queryH.ServeHTTP(afterRec, descAfter)
	afterXML := afterRec.Body.String()
	if !strings.Contains(afterXML, "<BackupRetentionPeriod>7</BackupRetentionPeriod>") ||
		!strings.Contains(afterXML, "<DeletionProtection>true</DeletionProtection>") {
		t.Fatalf("describe after modify missing settings: %s", afterXML)
	}
}

func TestRDSQuery_proxyCreateDescribe(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	queryH, err := NewAWSQueryHandler(slog.Default(), config.Auth{Region: "us-east-1"}, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("NewAWSQueryHandler: %v", err)
	}
	queryH.RDS = rds.NewHandler(store, "us-east-1", "123456789012", &rds.MockSidecar{})

	createBody := url.Values{
		"Action":                   {"CreateDBProxy"},
		"Version":                  {"2014-10-31"},
		"DBProxyName":              {"demoapp-dev-proxy"},
		"EngineFamily":             {"POSTGRESQL"},
		"RoleArn":                  {"arn:aws:iam::123456789012:role/demoapp-proxy"},
		"VpcSubnetIds.member.1":    {"subnet-4"},
		"VpcSubnetIds.member.2":    {"subnet-5"},
		"RequireTLS":               {"true"},
		"IdleClientTimeout":        {"1800"},
		"DebugLogging":             {"false"},
		"Auth.member.1.AuthScheme": {"SECRETS"},
		"Auth.member.1.SecretArn":  {"arn:aws:secretsmanager:us-east-1:123456789012:secret:demoapp-db"},
		"Auth.member.1.IAMAuth":    {"DISABLED"},
	}.Encode()
	createReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(createBody))
	createReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	createRec := httptest.NewRecorder()
	queryH.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateDBProxy status=%d body=%s", createRec.Code, createRec.Body.String())
	}

	modBody := url.Values{
		"Action":            {"ModifyDBProxy"},
		"Version":           {"2014-10-31"},
		"DBProxyName":       {"demoapp-dev-proxy"},
		"IdleClientTimeout": {"600"},
		"DebugLogging":      {"true"},
	}.Encode()
	modReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(modBody))
	modReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	modRec := httptest.NewRecorder()
	queryH.ServeHTTP(modRec, modReq)
	if modRec.Code != http.StatusOK {
		t.Fatalf("ModifyDBProxy status=%d body=%s", modRec.Code, modRec.Body.String())
	}

	descBody := url.Values{
		"Action":      {"DescribeDBProxies"},
		"Version":     {"2014-10-31"},
		"DBProxyName": {"demoapp-dev-proxy"},
	}.Encode()
	descReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(descBody))
	descReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	descRec := httptest.NewRecorder()
	queryH.ServeHTTP(descRec, descReq)
	if descRec.Code != http.StatusOK {
		t.Fatalf("DescribeDBProxies status=%d body=%s", descRec.Code, descRec.Body.String())
	}
	xml := descRec.Body.String()
	if !strings.Contains(xml, "<IdleClientTimeout>600</IdleClientTimeout>") ||
		!strings.Contains(xml, "<DebugLogging>true</DebugLogging>") ||
		!strings.Contains(xml, "<DBProxies>") ||
		!strings.Contains(xml, "<member>") ||
		!strings.Contains(xml, "<Status>available</Status>") {
		t.Fatalf("describe after modify missing settings: %s", xml)
	}

	memberDescBody := url.Values{
		"Action":               {"DescribeDBProxies"},
		"Version":              {"2014-10-31"},
		"DBProxyName.member.1": {"demoapp-dev-proxy"},
	}.Encode()
	memberDescReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(memberDescBody))
	memberDescReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	memberDescRec := httptest.NewRecorder()
	queryH.ServeHTTP(memberDescRec, memberDescReq)
	if memberDescRec.Code != http.StatusOK || !strings.Contains(memberDescRec.Body.String(), "demoapp-dev-proxy") {
		t.Fatalf("DescribeDBProxies member filter status=%d body=%s", memberDescRec.Code, memberDescRec.Body.String())
	}

	regBody := url.Values{
		"Action":                         {"RegisterDBProxyTargets"},
		"Version":                        {"2014-10-31"},
		"DBProxyName":                    {"demoapp-dev-proxy"},
		"TargetGroupName":                {"default"},
		"DBInstanceIdentifiers.member.1": {"demoapp-dev"},
	}.Encode()
	regReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(regBody))
	regReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	regRec := httptest.NewRecorder()
	queryH.ServeHTTP(regRec, regReq)
	if strings.Contains(regRec.Body.String(), "Targets must contain at least one target") {
		t.Fatalf("RegisterDBProxyTargets ignored DBInstanceIdentifiers: %s", regRec.Body.String())
	}

	poolBody := url.Values{
		"Action":          {"ModifyDBProxyTargetGroup"},
		"Version":         {"2014-10-31"},
		"DBProxyName":     {"demoapp-dev-proxy"},
		"TargetGroupName": {"default"},
		"ConnectionPoolConfig.MaxConnectionsPercent":     {"50"},
		"ConnectionPoolConfig.MaxIdleConnectionsPercent": {"25"},
		"ConnectionPoolConfig.ConnectionBorrowTimeout":   {"120"},
	}.Encode()
	poolReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(poolBody))
	poolReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	poolRec := httptest.NewRecorder()
	queryH.ServeHTTP(poolRec, poolReq)
	if poolRec.Code != http.StatusOK {
		t.Fatalf("ModifyDBProxyTargetGroup status=%d body=%s", poolRec.Code, poolRec.Body.String())
	}

	groupsBody := url.Values{
		"Action":      {"DescribeDBProxyTargetGroups"},
		"Version":     {"2014-10-31"},
		"DBProxyName": {"demoapp-dev-proxy"},
	}.Encode()
	groupsReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(groupsBody))
	groupsReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	groupsRec := httptest.NewRecorder()
	queryH.ServeHTTP(groupsRec, groupsReq)
	if groupsRec.Code != http.StatusOK {
		t.Fatalf("DescribeDBProxyTargetGroups status=%d body=%s", groupsRec.Code, groupsRec.Body.String())
	}
	groupXML := groupsRec.Body.String()
	if !strings.Contains(groupXML, "<MaxConnectionsPercent>50</MaxConnectionsPercent>") ||
		!strings.Contains(groupXML, "<member>") {
		t.Fatalf("target group xml missing pool config: %s", groupXML)
	}
}

func TestRDSQueryValuesToJSON_parametersMember(t *testing.T) {
	t.Parallel()
	values := url.Values{
		"DBParameterGroupName":                  {"demoapp-postgres-params"},
		"Parameters.Parameter.1.ParameterName":  {"log_statement"},
		"Parameters.Parameter.1.ParameterValue": {"ddl"},
		"SubnetIds.SubnetIdentifier.1":          {"subnet-a"},
		"SubnetIds.SubnetIdentifier.2":          {"subnet-b"},
		"AllocatedStorage":                      {"20"},
		"SkipFinalSnapshot":                     {"true"},
		"Action":                                {"CreateDBInstance"},
	}
	raw, err := rdsQueryValuesToJSON(values)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("json: %v body=%s", err, raw)
	}
	if parsed["DBParameterGroupName"] != "demoapp-postgres-params" {
		t.Fatalf("name: %+v", parsed)
	}
	if parsed["AllocatedStorage"].(float64) != 20 {
		t.Fatalf("AllocatedStorage: %+v", parsed["AllocatedStorage"])
	}
	if parsed["SkipFinalSnapshot"] != true {
		t.Fatalf("SkipFinalSnapshot: %+v", parsed["SkipFinalSnapshot"])
	}
	params, _ := parsed["Parameters"].([]any)
	if len(params) != 1 {
		t.Fatalf("Parameters: %+v", parsed["Parameters"])
	}
	subnets, _ := parsed["SubnetIds"].([]any)
	if len(subnets) != 2 || subnets[0] != "subnet-a" || subnets[1] != "subnet-b" {
		t.Fatalf("SubnetIds: %+v", parsed["SubnetIds"])
	}
}

func TestRDSQueryValuesToJSON_cloudwatchLogsKeepWrapper(t *testing.T) {
	t.Parallel()
	values := url.Values{
		"DBInstanceIdentifier": {"demoapp-dev"},
		"CloudwatchLogsExportConfiguration.EnableLogTypes.member.1": {"postgresql"},
		"Action": {"ModifyDBInstance"},
	}
	raw, err := rdsQueryValuesToJSON(values)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("json: %v body=%s", err, raw)
	}
	cfg, ok := parsed["CloudwatchLogsExportConfiguration"].(map[string]any)
	if !ok {
		t.Fatalf("expected wrapper map, got %s", raw)
	}
	logs, _ := cfg["EnableLogTypes"].([]any)
	if len(logs) != 1 || logs[0] != "postgresql" {
		t.Fatalf("EnableLogTypes: %+v", cfg)
	}
}

func TestRDSQueryValuesToJSON_filtersMember(t *testing.T) {
	t.Parallel()
	values := url.Values{
		"Filters.member.1.Name":            {"dbi-resource-id"},
		"Filters.member.1.Values.member.1": {"db-C61035BEC7B93F99"},
		"Action":                           {"DescribeDBInstances"},
	}
	raw, err := rdsQueryValuesToJSON(values)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("json: %v body=%s", err, raw)
	}
	filters, _ := parsed["Filters"].([]any)
	if len(filters) != 1 {
		t.Fatalf("Filters: %s", raw)
	}
	f, _ := filters[0].(map[string]any)
	if f["Name"] != "dbi-resource-id" {
		t.Fatalf("filter name: %+v", f)
	}
	vals, _ := f["Values"].([]any)
	if len(vals) != 1 || vals[0] != "db-C61035BEC7B93F99" {
		t.Fatalf("filter values: %+v", f)
	}
}
