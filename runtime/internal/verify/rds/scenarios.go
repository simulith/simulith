package rds

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsrds "github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/aws/aws-sdk-go-v2/service/rds/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "db-instance-lifecycle", run: scenarioDBInstanceLifecycle},
	{name: "db-proxy-tcp-connect", run: scenarioDBProxyTCPConnect},
}

func scenarioDBInstanceLifecycle(env *env) error {
	if err := requireDocker(); err != nil {
		return err
	}

	subnetName := env.resourceName("subnet")
	paramName := env.resourceName("params")
	instanceID := env.resourceName("db")
	defer env.cleanupAWSParameterGroup(paramName)

	if err := env.sim.createDBSubnetGroup(env.ctx, subnetName, "simulith verify", []string{"subnet-verify-a", "subnet-verify-b"}); err != nil {
		return fmt.Errorf("simulith create db subnet group: %w", err)
	}
	defer env.sim.deleteDBSubnetGroup(env.ctx, subnetName)

	if err := env.sim.createDBParameterGroup(env.ctx, paramName, "postgres15", "simulith verify"); err != nil {
		return fmt.Errorf("simulith create db parameter group: %w", err)
	}
	defer env.sim.deleteDBParameterGroup(env.ctx, paramName)

	if err := env.sim.createDBInstance(env.ctx, map[string]any{
		"DBInstanceIdentifier": instanceID,
		"Engine":               "postgres",
		"EngineVersion":        "15.13",
		"DBInstanceClass":      "db.t3.micro",
		"AllocatedStorage":     20,
		"MasterUsername":       "verifyuser",
		"MasterUserPassword":   "verify-pass",
		"DBSubnetGroupName":    subnetName,
		"DBParameterGroupName": paramName,
	}); err != nil {
		return wrapSidecarStartError(fmt.Errorf("simulith create db instance: %w", err))
	}
	defer env.sim.deleteDBInstance(env.ctx, instanceID)

	simDesc, err := env.sim.describeDBInstances(env.ctx, instanceID)
	if err != nil {
		return fmt.Errorf("simulith describe db instance: %w", err)
	}
	if len(simDesc.DBInstances) != 1 {
		return fmt.Errorf("simulith: expected one db instance")
	}
	if simDesc.DBInstances[0].DBInstanceIdentifier != instanceID {
		return fmt.Errorf("simulith: instance id mismatch")
	}
	if simDesc.DBInstances[0].DBInstanceStatus != "available" {
		return fmt.Errorf("simulith: instance not available")
	}
	if simDesc.DBInstances[0].Endpoint == nil || simDesc.DBInstances[0].Endpoint.Address == "" {
		return fmt.Errorf("simulith: missing instance endpoint")
	}

	if err := env.sim.modifyDBParameterGroup(env.ctx, paramName, []map[string]string{
		{"ParameterName": "log_statement", "ParameterValue": "ddl", "ApplyMethod": "immediate"},
	}); err != nil {
		return fmt.Errorf("simulith modify db parameter group: %w", err)
	}
	if err := env.sim.describeDBParameters(env.ctx, paramName); err != nil {
		return fmt.Errorf("simulith describe db parameters: %w", err)
	}
	if err := env.sim.modifyDBInstance(env.ctx, instanceID, map[string]any{
		"BackupRetentionPeriod": 7,
		"DeletionProtection":    true,
	}); err != nil {
		return fmt.Errorf("simulith modify db instance: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.CreateDBParameterGroup(env.ctx, &awsrds.CreateDBParameterGroupInput{
		DBParameterGroupName:   aws.String(paramName),
		DBParameterGroupFamily: aws.String("postgres15"),
		Description:            aws.String("simulith verify"),
	}); err != nil {
		return fmt.Errorf("aws create db parameter group: %w", err)
	}
	env.registerAWSParameterGroup(paramName)

	awsDesc, err := env.aws.DescribeDBParameterGroups(env.ctx, &awsrds.DescribeDBParameterGroupsInput{
		DBParameterGroupName: aws.String(paramName),
	})
	if err != nil {
		return fmt.Errorf("aws describe db parameter group: %w", err)
	}

	simPGDesc, err := env.sim.describeDBParameterGroups(env.ctx, paramName)
	if err != nil {
		return fmt.Errorf("simulith describe db parameter group: %w", err)
	}
	if err := compareOutputs(awsDesc, simPGDesc); err != nil {
		return err
	}

	return nil
}

func scenarioDBProxyTCPConnect(env *env) error {
	if err := requireDocker(); err != nil {
		return err
	}

	subnetName := env.resourceName("proxy-subnet")
	instanceID := env.resourceName("proxy-db")
	proxyName := env.resourceName("proxy")

	if err := env.sim.createDBSubnetGroup(env.ctx, subnetName, "simulith verify", []string{"subnet-verify-a", "subnet-verify-b"}); err != nil {
		return err
	}
	defer env.sim.deleteDBSubnetGroup(env.ctx, subnetName)

	if err := env.sim.createDBInstance(env.ctx, map[string]any{
		"DBInstanceIdentifier": instanceID,
		"Engine":               "postgres",
		"MasterUsername":       "verifyuser",
		"MasterUserPassword":   "verify-pass",
		"DBSubnetGroupName":    subnetName,
	}); err != nil {
		return wrapSidecarStartError(fmt.Errorf("simulith create db instance: %w", err))
	}
	defer env.sim.deleteDBInstance(env.ctx, instanceID)

	roleArn := "arn:aws:iam::123456789012:role/simulith-verify-rds-proxy"
	secretArn := "arn:aws:secretsmanager:us-east-1:123456789012:secret:verify-db"

	if err := env.sim.createDBProxy(env.ctx, map[string]any{
		"DBProxyName":         proxyName,
		"EngineFamily":        "POSTGRESQL",
		"RoleArn":             roleArn,
		"VpcSubnetIds":        []string{"subnet-a", "subnet-b"},
		"VpcSecurityGroupIds": []string{"sg-proxy"},
		"RequireTLS":          true,
		"Auth": []map[string]string{
			{
				"AuthScheme": "SECRETS",
				"SecretArn":  secretArn,
				"IAMAuth":    "DISABLED",
			},
		},
	}); err != nil {
		return fmt.Errorf("simulith create db proxy: %w", err)
	}
	defer env.sim.deleteDBProxy(env.ctx, proxyName)

	targetGroup := proxyName + "/default"
	if err := env.sim.registerDBProxyTargets(env.ctx, proxyName, targetGroup, instanceID, 5432); err != nil {
		return fmt.Errorf("simulith register db proxy targets: %w", err)
	}

	desc, err := env.sim.describeDBProxies(env.ctx, proxyName)
	if err != nil {
		return fmt.Errorf("simulith describe db proxies: %w", err)
	}
	if len(desc.DBProxies) != 1 {
		return fmt.Errorf("simulith: expected one db proxy")
	}
	endpoint := desc.DBProxies[0].Endpoint
	if endpoint == "" {
		return fmt.Errorf("simulith: missing proxy endpoint")
	}
	if desc.DBProxies[0].Status != "available" {
		return fmt.Errorf("simulith: proxy not available")
	}

	if err := env.sim.modifyDBProxy(env.ctx, proxyName, map[string]any{
		"IdleClientTimeout": 600,
		"DebugLogging":      true,
	}); err != nil {
		return fmt.Errorf("simulith modify db proxy: %w", err)
	}
	if err := env.sim.modifyDBProxyTargetGroup(env.ctx, proxyName, "default", map[string]any{
		"MaxConnectionsPercent":     50,
		"MaxIdleConnectionsPercent": 25,
		"ConnectionBorrowTimeout":   120,
	}); err != nil {
		return fmt.Errorf("simulith modify db proxy target group: %w", err)
	}
	if err := env.sim.describeDBProxyTargetGroups(env.ctx, proxyName); err != nil {
		return fmt.Errorf("simulith describe db proxy target groups: %w", err)
	}

	if err := dialTCPWithRetry(env.ctx, endpoint, 5*time.Second); err != nil {
		return fmt.Errorf("simulith proxy tcp connect: %w", err)
	}

	if err := env.sim.deregisterDBProxyTargets(env.ctx, proxyName, targetGroup, instanceID); err != nil {
		return fmt.Errorf("simulith deregister db proxy targets: %w", err)
	}

	return nil
}

func requireDocker() error {
	if _, err := exec.LookPath("docker"); err != nil {
		return newSkipError("docker not available on host PATH (required for RDS sidecar verify)")
	}
	if err := exec.Command("docker", "info").Run(); err != nil {
		return newSkipError("docker daemon not available (required for RDS sidecar verify)")
	}
	return nil
}

// wrapSidecarStartError skips when Simulith cannot exec docker (e.g. runtime inside a container without DinD).
func wrapSidecarStartError(err error) error {
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "sidecar") && strings.Contains(msg, "docker") {
		return newSkipError("Simulith runtime cannot start Postgres sidecar (docker required on Simulith host, not verify client)")
	}
	return err
}

func dialTCPWithRetry(ctx context.Context, address string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		d := net.Dialer{Timeout: 500 * time.Millisecond}
		conn, err := d.DialContext(ctx, "tcp", address)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	if lastErr != nil {
		return lastErr
	}
	return fmt.Errorf("timeout dialing %s", address)
}

func (env *env) cleanupAWSParameterGroup(name string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil || name == "" {
		return
	}
	_, err := env.aws.DeleteDBParameterGroup(env.ctx, &awsrds.DeleteDBParameterGroupInput{
		DBParameterGroupName: aws.String(name),
	})
	if err != nil {
		var notFound *types.DBParameterGroupNotFoundFault
		if errors.As(err, &notFound) {
			env.untrackAWSParameterGroup(name)
			return
		}
		fmt.Fprintf(env.output, "  warn: could not delete AWS parameter group %q: %v\n", name, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, name)
		}
		return
	}
	env.untrackAWSParameterGroup(name)
}

func compareOutputs(awsOut, simOut any) error {
	awsJSON, err := compare.MarshalOutput(awsOut)
	if err != nil {
		return fmt.Errorf("marshal aws output: %w", err)
	}
	simJSON, err := compare.MarshalOutput(simOut)
	if err != nil {
		return fmt.Errorf("marshal simulith output: %w", err)
	}
	ok, diff, detail := compare.EqualRDSWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}

func normalizeResourceName(s string) string {
	return strings.ReplaceAll(s, "_", "-")
}
