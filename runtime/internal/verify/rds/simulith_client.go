package rds

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/protocol/sigv4"
)

const rdsJSONTargetPrefix = "AmazonRDSv2014-10-31."

// simulithClient calls Simulith RDS over AWS JSON 1.1 (not the official RDS SDK, which uses awsQuery).
type simulithClient struct {
	endpoint string
	region   string
	http     *http.Client
}

func newSimulithClient(region, endpoint string) *simulithClient {
	if region == "" {
		region = "us-east-1"
	}
	return &simulithClient{
		endpoint: strings.TrimRight(endpoint, "/"),
		region:   region,
		http:     http.DefaultClient,
	}
}

func (c *simulithClient) invoke(ctx context.Context, op string, input any, output any) error {
	body, err := json.Marshal(input)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", rdsJSONTargetPrefix+op)
	if err := sigv4.SignRequest(req, body, "test", "secret", c.region, "rds", time.Now().UTC()); err != nil {
		return fmt.Errorf("sign request: %w", err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("operation error RDS: %s, https response error StatusCode: %d, body: %s",
			op, resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	if output == nil {
		return nil
	}
	if err := json.Unmarshal(respBody, output); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

type dbInstanceEndpoint struct {
	Address string `json:"Address"`
	Port    int32  `json:"Port"`
}

type dbInstance struct {
	DBInstanceIdentifier string              `json:"DBInstanceIdentifier"`
	DBInstanceStatus     string              `json:"DBInstanceStatus"`
	Endpoint             *dbInstanceEndpoint `json:"Endpoint"`
}

type describeDBInstancesOutput struct {
	DBInstances []dbInstance `json:"DBInstances"`
}

type dbProxy struct {
	Endpoint string `json:"Endpoint"`
	Status   string `json:"Status"`
}

type describeDBProxiesOutput struct {
	DBProxies []dbProxy `json:"DBProxies"`
}

type dbParameterGroup struct {
	DBParameterGroupName string `json:"DBParameterGroupName"`
}

type describeDBParameterGroupsOutput struct {
	DBParameterGroups []dbParameterGroup `json:"DBParameterGroups"`
}

func (c *simulithClient) createDBSubnetGroup(ctx context.Context, name, description string, subnetIDs []string) error {
	return c.invoke(ctx, "CreateDBSubnetGroup", map[string]any{
		"DBSubnetGroupName":        name,
		"DBSubnetGroupDescription": description,
		"SubnetIds":                subnetIDs,
	}, nil)
}

func (c *simulithClient) deleteDBSubnetGroup(ctx context.Context, name string) {
	_ = c.invoke(ctx, "DeleteDBSubnetGroup", map[string]string{
		"DBSubnetGroupName": name,
	}, nil)
}

func (c *simulithClient) createDBParameterGroup(ctx context.Context, name, family, description string) error {
	return c.invoke(ctx, "CreateDBParameterGroup", map[string]any{
		"DBParameterGroupName":   name,
		"DBParameterGroupFamily": family,
		"Description":            description,
	}, nil)
}

func (c *simulithClient) describeDBParameterGroups(ctx context.Context, name string) (*describeDBParameterGroupsOutput, error) {
	var out describeDBParameterGroupsOutput
	if err := c.invoke(ctx, "DescribeDBParameterGroups", map[string]string{
		"DBParameterGroupName": name,
	}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *simulithClient) deleteDBParameterGroup(ctx context.Context, name string) {
	_ = c.invoke(ctx, "DeleteDBParameterGroup", map[string]string{
		"DBParameterGroupName": name,
	}, nil)
}

func (c *simulithClient) modifyDBParameterGroup(ctx context.Context, name string, parameters []map[string]string) error {
	return c.invoke(ctx, "ModifyDBParameterGroup", map[string]any{
		"DBParameterGroupName": name,
		"Parameters":           parameters,
	}, nil)
}

func (c *simulithClient) describeDBParameters(ctx context.Context, name string) error {
	return c.invoke(ctx, "DescribeDBParameters", map[string]string{
		"DBParameterGroupName": name,
		"Source":               "user",
	}, nil)
}

func (c *simulithClient) modifyDBInstance(ctx context.Context, id string, fields map[string]any) error {
	input := map[string]any{"DBInstanceIdentifier": id}
	for k, v := range fields {
		input[k] = v
	}
	return c.invoke(ctx, "ModifyDBInstance", input, nil)
}

func (c *simulithClient) createDBInstance(ctx context.Context, input map[string]any) error {
	return c.invoke(ctx, "CreateDBInstance", input, nil)
}

func (c *simulithClient) describeDBInstances(ctx context.Context, id string) (*describeDBInstancesOutput, error) {
	var out describeDBInstancesOutput
	if err := c.invoke(ctx, "DescribeDBInstances", map[string]string{
		"DBInstanceIdentifier": id,
	}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *simulithClient) deleteDBInstance(ctx context.Context, id string) {
	_ = c.invoke(ctx, "DeleteDBInstance", map[string]any{
		"DBInstanceIdentifier": id,
		"SkipFinalSnapshot":    true,
	}, nil)
}

func (c *simulithClient) createDBProxy(ctx context.Context, input map[string]any) error {
	return c.invoke(ctx, "CreateDBProxy", input, nil)
}

func (c *simulithClient) describeDBProxies(ctx context.Context, name string) (*describeDBProxiesOutput, error) {
	var out describeDBProxiesOutput
	if err := c.invoke(ctx, "DescribeDBProxies", map[string]string{
		"DBProxyName": name,
	}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *simulithClient) deleteDBProxy(ctx context.Context, name string) {
	_ = c.invoke(ctx, "DeleteDBProxy", map[string]string{
		"DBProxyName": name,
	}, nil)
}

func (c *simulithClient) registerDBProxyTargets(ctx context.Context, proxyName, targetGroup, instanceID string, port int32) error {
	return c.invoke(ctx, "RegisterDBProxyTargets", map[string]any{
		"DBProxyName":     proxyName,
		"TargetGroupName": targetGroup,
		"Targets": []map[string]any{
			{
				"DBInstanceIdentifier": instanceID,
				"Port":                 port,
				"Type":                 "RDS_INSTANCE",
			},
		},
	}, nil)
}

func (c *simulithClient) deregisterDBProxyTargets(ctx context.Context, proxyName, targetGroup, instanceID string) error {
	return c.invoke(ctx, "DeregisterDBProxyTargets", map[string]any{
		"DBProxyName":     proxyName,
		"TargetGroupName": targetGroup,
		"Targets": []map[string]string{
			{"DBInstanceIdentifier": instanceID},
		},
	}, nil)
}

func (c *simulithClient) modifyDBProxy(ctx context.Context, name string, fields map[string]any) error {
	input := map[string]any{"DBProxyName": name}
	for k, v := range fields {
		input[k] = v
	}
	return c.invoke(ctx, "ModifyDBProxy", input, nil)
}

func (c *simulithClient) modifyDBProxyTargetGroup(ctx context.Context, proxyName, targetGroup string, pool map[string]any) error {
	return c.invoke(ctx, "ModifyDBProxyTargetGroup", map[string]any{
		"DBProxyName":          proxyName,
		"TargetGroupName":      targetGroup,
		"ConnectionPoolConfig": pool,
	}, nil)
}

func (c *simulithClient) describeDBProxyTargetGroups(ctx context.Context, proxyName string) error {
	return c.invoke(ctx, "DescribeDBProxyTargetGroups", map[string]string{
		"DBProxyName": proxyName,
	}, nil)
}
