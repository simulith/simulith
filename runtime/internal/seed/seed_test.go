package seed_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/seed"
	"github.com/simulith/simulith/runtime/internal/services/rds"
	"github.com/simulith/simulith/runtime/internal/state"
)

func seedApplyOpts(region string) seed.ApplyOptions {
	return seed.ApplyOptions{
		Region:     region,
		RDSSidecar: &rds.MockSidecar{NextHostPort: 15432},
	}
}

func seedClearOpts() seed.ClearOptions {
	return seed.ClearOptions{RDSSidecar: &rds.MockSidecar{}}
}

func TestLoad_defaultFixture(t *testing.T) {
	t.Parallel()

	fixture, err := seed.Load("")
	if err != nil {
		t.Fatalf("Load default: %v", err)
	}
	if len(fixture.DynamoDB.Tables) == 0 {
		t.Fatal("expected dynamodb tables")
	}
	if len(fixture.SQS.Queues) == 0 {
		t.Fatal("expected sqs queues")
	}
	if len(fixture.SSM.Parameters) < 2 {
		t.Fatalf("expected ssm parameters, got %d", len(fixture.SSM.Parameters))
	}
	if len(fixture.S3.Buckets) == 0 {
		t.Fatal("expected s3 buckets")
	}
	if len(fixture.Lambda.Functions) == 0 {
		t.Fatal("expected lambda functions")
	}
	if len(fixture.APIGateway.RestAPIs) == 0 {
		t.Fatal("expected apigateway rest apis")
	}
	if len(fixture.SecretsManager.Secrets) == 0 {
		t.Fatal("expected secretsmanager secrets")
	}
	if len(fixture.EventBridge.Rules) == 0 {
		t.Fatal("expected eventbridge rules")
	}
	if len(fixture.CloudWatchLogs.LogGroups) == 0 {
		t.Fatal("expected cloudwatch log groups")
	}
	if len(fixture.Cognito.UserPools) == 0 {
		t.Fatal("expected cognito user pools")
	}
	if len(fixture.SES.Identities) == 0 {
		t.Fatal("expected ses identities")
	}
	if len(fixture.SES.Templates) == 0 {
		t.Fatal("expected ses templates")
	}
	if len(fixture.RDS.Instances) == 0 {
		t.Fatal("expected rds instances")
	}
	if len(fixture.KMS.Keys) == 0 {
		t.Fatal("expected kms keys")
	}
	if len(fixture.IAM.Roles) == 0 {
		t.Fatal("expected iam roles")
	}
	if len(fixture.Route53.HostedZones) == 0 {
		t.Fatal("expected route53 hosted zones")
	}
	if len(fixture.ACM.Certificates) == 0 {
		t.Fatal("expected acm certificates")
	}
	if len(fixture.CloudFront.OriginAccessControls) == 0 {
		t.Fatal("expected cloudfront origin access controls")
	}
	if len(fixture.CloudFront.Distributions) == 0 {
		t.Fatal("expected cloudfront distributions")
	}
}

func TestLoad_customFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"dynamodb":{"tables":[{"name":"T","definition":{"TableName":"T","KeySchema":[{"AttributeName":"Id","KeyType":"HASH"}],"AttributeDefinitions":[{"AttributeName":"Id","AttributeType":"S"}]},"items":[]}]},"sqs":{"queues":[]}}`), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	fixture, err := seed.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if fixture.DynamoDB.Tables[0].Name != "T" {
		t.Fatalf("got %q", fixture.DynamoDB.Tables[0].Name)
	}
}

func TestApply_andClearTargets(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: t.TempDir() + "/state.db"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	fixture, err := seed.Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := seed.ClearTargets(ctx, store, seedClearOpts()); err != nil {
		t.Fatalf("ClearTargets: %v", err)
	}
	if err := seed.Apply(ctx, store, fixture, seedApplyOpts("us-east-1")); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if _, err := store.GetTable(ctx, "Demo"); err != nil {
		t.Fatalf("GetTable Demo: %v", err)
	}
	if _, err := store.GetQueue(ctx, "demo-queue"); err != nil {
		t.Fatalf("GetQueue demo-queue: %v", err)
	}

	msgs, err := store.ReceiveMessages(ctx, "demo-queue", 1, 0, false)
	if err != nil || len(msgs) != 1 || msgs[0].Body != "hello from seed" {
		t.Fatalf("ReceiveMessages: %+v err=%v", msgs, err)
	}

	p, err := store.GetParameter(ctx, "/app/demo/api-url")
	if err != nil || p == nil || p.Value != "http://localhost:8080" {
		t.Fatalf("GetParameter api-url: %+v err=%v", p, err)
	}
	p2, err := store.GetParameter(ctx, "/app/demo/env")
	if err != nil || p2 == nil || p2.Value != "local" {
		t.Fatalf("GetParameter env: %+v err=%v", p2, err)
	}

	if _, err := store.GetBucket(ctx, "demo-bucket"); err != nil {
		t.Fatalf("GetBucket demo-bucket: %v", err)
	}
	obj, body, err := store.GetObject(ctx, "demo-bucket", "readme.txt")
	if err != nil || string(body) != "hello from seed" {
		t.Fatalf("GetObject readme.txt: obj=%+v body=%q err=%v", obj, body, err)
	}
	if _, body, err := store.GetObject(ctx, "demo-bucket", "config/app.json"); err != nil || !strings.Contains(string(body), `"env":"local"`) {
		t.Fatalf("GetObject config/app.json: body=%q err=%v", body, err)
	}

	notif, err := store.GetBucketNotificationConfiguration(ctx, "demo-bucket")
	if err != nil {
		t.Fatalf("GetBucketNotificationConfiguration demo-bucket: %v", err)
	}
	if len(notif.LambdaFunctionConfigurations) != 1 {
		t.Fatalf("notification configs: %+v", notif)
	}
	lc := notif.LambdaFunctionConfigurations[0]
	if lc.LambdaFunctionArn != "arn:aws:lambda:us-east-1:000000000000:function:demo-fn" {
		t.Fatalf("lambda arn: %q", lc.LambdaFunctionArn)
	}
	if lc.FilterPrefix != "uploads/" || lc.ID != "seed-demo-bucket-uploads" {
		t.Fatalf("notification filter/id: %+v", lc)
	}

	fn, err := store.GetFunction(ctx, "demo-fn")
	if err != nil {
		t.Fatalf("GetFunction demo-fn: %v", err)
	}
	if fn.Runtime != "nodejs20.x" || fn.Handler != "index.handler" {
		t.Fatalf("demo-fn config: %+v", fn)
	}
	zipPath := filepath.Join(store.LambdaDataDir(), "demo-fn", "code.zip")
	if _, err := os.Stat(zipPath); err != nil {
		t.Fatalf("demo-fn code.zip missing: %v", err)
	}
	esms, err := store.ListEventSourceMappings(ctx, "demo-fn")
	if err != nil || len(esms) != 1 {
		t.Fatalf("ListEventSourceMappings demo-fn: %+v err=%v", esms, err)
	}
	if esms[0].EventSourceArn != "arn:aws:sqs:us-east-1:000000000000:demo-queue" {
		t.Fatalf("ESM arn: got %q", esms[0].EventSourceArn)
	}
	if esms[0].Enabled || esms[0].State != "Disabled" {
		t.Fatalf("seed ESM enabled=%v state=%q, want disabled", esms[0].Enabled, esms[0].State)
	}

	api, err := store.GetRestAPI(ctx, "demoapi001")
	if err != nil {
		t.Fatalf("GetRestAPI demoapi001: %v", err)
	}
	if api.Name != "demo-api" {
		t.Fatalf("demo-api name: got %q", api.Name)
	}
	stage, err := store.GetStage(ctx, "demoapi001", "dev")
	if err != nil || stage.DeploymentID != "depdemo001" {
		t.Fatalf("GetStage dev: %+v err=%v", stage, err)
	}
	integration, err := store.GetIntegration(ctx, "demoapi001", "resproxy01", "ANY")
	if err != nil || integration.Type != "AWS_PROXY" {
		t.Fatalf("GetIntegration: %+v err=%v", integration, err)
	}

	sec, err := store.GetSecretByName(ctx, "demo-secret")
	if err != nil {
		t.Fatalf("GetSecretByName demo-secret: %v", err)
	}
	if sec.SecretString != "hello from seed" || sec.Description != "Seed demo secret" {
		t.Fatalf("demo-secret: %+v", sec)
	}
	if sec.VersionID != "seedver001" {
		t.Fatalf("demo-secret version: got %q", sec.VersionID)
	}

	rule, err := store.GetRule(ctx, "default", "demo-rule")
	if err != nil {
		t.Fatalf("GetRule demo-rule: %v", err)
	}
	if rule.ScheduleExpression != "rate(5 minutes)" || rule.State != "ENABLED" {
		t.Fatalf("demo-rule: %+v", rule)
	}
	if rule.ARN != "arn:aws:events:us-east-1:000000000000:rule/demo-rule" {
		t.Fatalf("demo-rule ARN: got %q", rule.ARN)
	}
	targets, err := store.ListTargets(ctx, "default", "demo-rule")
	if err != nil || len(targets) != 1 {
		t.Fatalf("ListTargets demo-rule: %+v err=%v", targets, err)
	}
	if targets[0].TargetID != "1" || targets[0].ARN != "arn:aws:lambda:us-east-1:000000000000:function:demo-fn" {
		t.Fatalf("demo-rule target: %+v", targets[0])
	}

	logGroup, err := store.GetLogGroup(ctx, "/aws/lambda/demo-fn")
	if err != nil {
		t.Fatalf("GetLogGroup /aws/lambda/demo-fn: %v", err)
	}
	if logGroup.ARN != "arn:aws:logs:us-east-1:000000000000:log-group:/aws/lambda/demo-fn" {
		t.Fatalf("demo log group ARN: got %q", logGroup.ARN)
	}
	streams, err := store.ListLogStreams(ctx, "/aws/lambda/demo-fn", "", 10)
	if err != nil || len(streams) != 1 {
		t.Fatalf("ListLogStreams demo-fn: %+v err=%v", streams, err)
	}
	events, err := store.ListLogEvents(ctx, "/aws/lambda/demo-fn", streams[0].Name, 10)
	if err != nil || len(events) != 3 {
		t.Fatalf("ListLogEvents demo-fn: %+v err=%v", events, err)
	}
	if events[1].Message != "hello from seed" {
		t.Fatalf("demo log event: got %q", events[1].Message)
	}

	pool, err := store.GetUserPool(ctx, "us-east-1_demopool1")
	if err != nil {
		t.Fatalf("GetUserPool demo-pool: %v", err)
	}
	if pool.Name != "demo-pool" {
		t.Fatalf("demo-pool name: got %q", pool.Name)
	}
	if pool.ARN != "arn:aws:cognito-idp:us-east-1:000000000000:userpool/us-east-1_demopool1" {
		t.Fatalf("demo-pool ARN: got %q", pool.ARN)
	}
	if pool.JWKSJSON == "" || pool.PrivateKeyPEM == "" {
		t.Fatalf("demo-pool missing JWKS/private key")
	}
	client, err := store.GetUserPoolClient(ctx, "us-east-1_demopool1", "seeddemoclient000000000001")
	if err != nil {
		t.Fatalf("GetUserPoolClient demo-client: %v", err)
	}
	if client.ClientName != "demo-client" {
		t.Fatalf("demo-client: %+v", client)
	}
	group, err := store.GetGroup(ctx, "us-east-1_demopool1", "admin")
	if err != nil {
		t.Fatalf("GetGroup admin: %v", err)
	}
	if group.Description != "Seed demo group" {
		t.Fatalf("admin group: %+v", group)
	}

	identity, err := store.GetIdentity(ctx, "demo@simulith.local")
	if err != nil {
		t.Fatalf("GetIdentity demo@simulith.local: %v", err)
	}
	if identity.VerificationStatus != "Success" {
		t.Fatalf("demo identity status: %+v", identity)
	}
	topicARN := "arn:aws:sns:us-east-1:000000000000:demo-alarm"
	if _, err := store.GetTopicByARN(ctx, topicARN); err != nil {
		t.Fatalf("GetTopicByARN demo-alarm: %v", err)
	}

	tmpl, err := store.GetTemplate(ctx, "demo-template")
	if err != nil {
		t.Fatalf("GetTemplate demo-template: %v", err)
	}
	if tmpl.Subject == "" || tmpl.HTML == "" {
		t.Fatalf("demo-template: %+v", tmpl)
	}
	outbox, err := store.ListOutboxMessages(ctx, 10)
	if err != nil || len(outbox) != 1 {
		t.Fatalf("ListOutboxMessages: %+v err=%v", outbox, err)
	}
	if outbox[0].Source != "demo@simulith.local" || outbox[0].TemplateName != "demo-template" {
		t.Fatalf("seed outbox: %+v", outbox[0])
	}

	vpc, err := store.GetVPC(ctx, "vpc-0demovpc00000001")
	if err != nil {
		t.Fatalf("GetVPC demo-vpc: %v", err)
	}
	if vpc.CIDRBlock != "10.0.0.0/16" || !vpc.EnableDNSSupport {
		t.Fatalf("demo-vpc: %+v", vpc)
	}
	if vpc.Tags["Name"] != "demo-vpc" {
		t.Fatalf("demo-vpc tags: %+v", vpc.Tags)
	}

	subnet, err := store.GetSubnet(ctx, "subnet-0demosub0000001")
	if err != nil {
		t.Fatalf("GetSubnet demo-subnet: %v", err)
	}
	if subnet.VPCID != "vpc-0demovpc00000001" || subnet.CIDRBlock != "10.0.1.0/24" {
		t.Fatalf("demo-subnet: %+v", subnet)
	}
	if subnet.AvailabilityZone != "us-east-1a" {
		t.Fatalf("demo-subnet AZ: got %q", subnet.AvailabilityZone)
	}

	sg, err := store.GetSecurityGroup(ctx, "sg-0demopgsg00000001")
	if err != nil {
		t.Fatalf("GetSecurityGroup demo-postgres-sg: %v", err)
	}
	if sg.GroupName != "demo-postgres-sg" || sg.VPCID != "vpc-0demovpc00000001" {
		t.Fatalf("demo-postgres-sg: %+v", sg)
	}
	if len(sg.Rules) != 2 {
		t.Fatalf("demo-postgres-sg rules: %+v", sg.Rules)
	}

	ec2sg, err := store.GetSecurityGroup(ctx, "sg-0demoec2sg0000001")
	if err != nil {
		t.Fatalf("GetSecurityGroup demo-ec2-sg: %v", err)
	}
	if ec2sg.GroupName != "demo-ec2-sg" || ec2sg.VPCID != "vpc-0demovpc00000001" {
		t.Fatalf("demo-ec2-sg: %+v", ec2sg)
	}
	if len(ec2sg.Rules) != 2 {
		t.Fatalf("demo-ec2-sg rules: %+v", ec2sg.Rules)
	}

	inst, err := store.GetInstance(ctx, "demo-db")
	if err != nil {
		t.Fatalf("GetInstance demo-db: %v", err)
	}
	if inst.Engine != "postgres" || inst.DBName != "demoapp" || inst.MasterUsername != "demoapp" {
		t.Fatalf("demo-db: %+v", inst)
	}
	if inst.EndpointAddress != "127.0.0.1" || inst.EndpointPort != 15432 {
		t.Fatalf("demo-db endpoint: %+v", inst)
	}
	if inst.ContainerName == "" {
		t.Fatalf("demo-db missing container name")
	}

	key, err := store.GetKey(ctx, "11111111-1111-4111-8111-111111111111")
	if err != nil {
		t.Fatalf("GetKey demo-key: %v", err)
	}
	if key.Description != "Seed demo CMK for Secrets Manager" || !key.Enabled {
		t.Fatalf("demo-key: %+v", key)
	}
	alias, err := store.GetAlias(ctx, "alias/demo-key")
	if err != nil || alias.TargetKeyID != key.KeyID {
		t.Fatalf("GetAlias demo-key: %+v err=%v", alias, err)
	}

	role, err := store.GetRole(ctx, "demo-rds-proxy-role")
	if err != nil {
		t.Fatalf("GetRole demo-rds-proxy-role: %v", err)
	}
	if role.Description != "Seed RDS Proxy IAM role" {
		t.Fatalf("demo-rds-proxy-role: %+v", role)
	}
	attachments, err := store.ListAttachedRolePolicies(ctx, "demo-rds-proxy-role")
	if err != nil || len(attachments) != 1 {
		t.Fatalf("ListAttachedRolePolicies demo-rds-proxy-role: %+v err=%v", attachments, err)
	}
	policy, err := store.GetPolicyByName(ctx, "demo-rds-proxy-policy")
	if err != nil {
		t.Fatalf("GetPolicyByName demo-rds-proxy-policy: %v", err)
	}
	if !strings.Contains(policy.Document, "secretsmanager:GetSecretValue") {
		t.Fatalf("demo-rds-proxy-policy document: %q", policy.Document)
	}

	zone, err := store.GetHostedZone(ctx, "Z0DEMOZONE00000001")
	if err != nil {
		t.Fatalf("GetHostedZone demo zone: %v", err)
	}
	if zone.Name != "demo.simulith.local." || zone.CallerReference != "seed-demo-zone" {
		t.Fatalf("demo zone: %+v", zone)
	}
	wwwA, err := store.GetRecordSet(ctx, zone.ZoneID, "www.demo.simulith.local.", "A")
	if err != nil {
		t.Fatalf("GetRecordSet www A: %v", err)
	}
	if wwwA.TTL != 300 || wwwA.RecordsJSON != `["127.0.0.1"]` {
		t.Fatalf("www A record: %+v", wwwA)
	}
	cdnCNAME, err := store.GetRecordSet(ctx, zone.ZoneID, "cdn.demo.simulith.local.", "CNAME")
	if err != nil {
		t.Fatalf("GetRecordSet cdn CNAME: %v", err)
	}
	if cdnCNAME.RecordsJSON != `["d0democdn00001.cloudfront.net"]` {
		t.Fatalf("cdn CNAME record: %+v", cdnCNAME)
	}

	demoCertARN := "arn:aws:acm:us-east-1:000000000000:certificate/22222222-2222-4222-8222-222222222222"
	cert, err := store.GetCertificate(ctx, demoCertARN)
	if err != nil {
		t.Fatalf("GetCertificate demo cert: %v", err)
	}
	if cert.DomainName != "demo.simulith.local" || cert.Status != "ISSUED" || cert.ClientToken != "seed-demo-cert" {
		t.Fatalf("demo cert: %+v", cert)
	}
	if cert.IssuedAt == "" {
		t.Fatalf("demo cert missing issuedAt: %+v", cert)
	}

	oac, err := store.GetOAC(ctx, "E0DEMOOAC00001")
	if err != nil {
		t.Fatalf("GetOAC demo-cdn-oac: %v", err)
	}
	if oac.Name != "demo-cdn-oac" || oac.OriginType != "s3" {
		t.Fatalf("demo-cdn-oac: %+v", oac)
	}

	dist, err := store.GetDistribution(ctx, "E0DEMOCF00001")
	if err != nil {
		t.Fatalf("GetDistribution demo-cdn: %v", err)
	}
	if dist.DomainName != "d0democdn00001.cloudfront.net" || dist.Status != "Deployed" || dist.CallerReference != "seed-demo-cdn" {
		t.Fatalf("demo-cdn distribution: %+v", dist)
	}
	if !strings.Contains(dist.ConfigJSON, "demo-bucket.s3.amazonaws.com") || !strings.Contains(dist.ConfigJSON, "E0DEMOOAC00001") {
		t.Fatalf("demo-cdn config: %s", dist.ConfigJSON)
	}

	if err := seed.ClearTargets(ctx, store, seedClearOpts()); err != nil {
		t.Fatalf("ClearTargets second: %v", err)
	}
	if err := seed.Apply(ctx, store, fixture, seedApplyOpts("us-east-1")); err != nil {
		t.Fatalf("Apply re-run: %v", err)
	}
}

func TestApply_noResetConflict(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	fixture, err := seed.Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := seed.Apply(ctx, store, fixture, seedApplyOpts("us-east-1")); err != nil {
		t.Fatalf("first Apply: %v", err)
	}
	if err := seed.Apply(ctx, store, fixture, seedApplyOpts("us-east-1")); err == nil {
		t.Fatal("expected conflict on second apply without pre-clear")
	}
}

func TestApply_ssmOnlyFixture(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "ssm-only.json")
	raw := `{
		"version":1,
		"dynamodb":{"tables":[]},
		"sqs":{"queues":[]},
		"ssm":{"parameters":[{"name":"/only/x","type":"String","value":"v1"}]}
	}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	fixture, err := seed.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	if err := seed.Apply(ctx, store, fixture, seed.ApplyOptions{}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	got, err := store.GetParameter(ctx, "/only/x")
	if err != nil || got.Value != "v1" {
		t.Fatalf("GetParameter: %+v err=%v", got, err)
	}
}

func TestClearTargets_clearsSSM(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx := context.Background()
	fixture, err := seed.Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := seed.Apply(ctx, store, fixture, seedApplyOpts("")); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if err := seed.ClearTargets(ctx, store, seedClearOpts()); err != nil {
		t.Fatalf("ClearTargets: %v", err)
	}
	if _, err := store.GetBucket(ctx, "demo-bucket"); err != state.ErrS3BucketNotFound {
		t.Fatalf("expected demo-bucket cleared, got %v", err)
	}
	if _, err := store.GetFunction(ctx, "demo-fn"); err != state.ErrFunctionNotFound {
		t.Fatalf("expected demo-fn cleared, got %v", err)
	}
	if _, err := store.GetRestAPI(ctx, "demoapi001"); err != state.ErrRestAPINotFound {
		t.Fatalf("expected demo-api cleared, got %v", err)
	}
	if _, err := store.GetSecretByName(ctx, "demo-secret"); err != state.ErrSecretNotFound {
		t.Fatalf("expected demo-secret cleared, got %v", err)
	}
	if _, err := store.GetRule(ctx, "default", "demo-rule"); err != state.ErrEventBridgeRuleNotFound {
		t.Fatalf("expected demo-rule cleared, got %v", err)
	}
	if _, err := store.GetLogGroup(ctx, "/aws/lambda/demo-fn"); err != state.ErrCloudWatchLogGroupNotFound {
		t.Fatalf("expected demo log group cleared, got %v", err)
	}
	if _, err := store.GetUserPool(ctx, "us-east-1_demopool1"); err != state.ErrCognitoPoolNotFound {
		t.Fatalf("expected demo-pool cleared, got %v", err)
	}
	if _, err := store.GetIdentity(ctx, "demo@simulith.local"); err != state.ErrSESIdentityNotFound {
		t.Fatalf("expected demo SES identity cleared, got %v", err)
	}
	if _, err := store.GetVPC(ctx, "vpc-0demovpc00000001"); err != state.ErrEC2VPCNotFound {
		t.Fatalf("expected demo-vpc cleared, got %v", err)
	}
	if _, err := store.GetInstance(ctx, "demo-db"); err != state.ErrRDSInstanceNotFound {
		t.Fatalf("expected demo-db cleared, got %v", err)
	}
	if _, err := store.GetKey(ctx, "11111111-1111-4111-8111-111111111111"); err != state.ErrKMSKeyNotFound {
		t.Fatalf("expected demo-key cleared, got %v", err)
	}
	if _, err := store.GetRole(ctx, "demo-rds-proxy-role"); err != state.ErrIAMRoleNotFound {
		t.Fatalf("expected demo-rds-proxy-role cleared, got %v", err)
	}
	if _, err := store.GetHostedZone(ctx, "Z0DEMOZONE00000001"); err != state.ErrRoute53ZoneNotFound {
		t.Fatalf("expected demo route53 zone cleared, got %v", err)
	}
	if _, err := store.GetCertificate(ctx, "arn:aws:acm:us-east-1:000000000000:certificate/22222222-2222-4222-8222-222222222222"); err != state.ErrACMCertificateNotFound {
		t.Fatalf("expected demo acm cert cleared, got %v", err)
	}
	if _, err := store.GetOAC(ctx, "E0DEMOOAC00001"); err != state.ErrCloudFrontOACNotFound {
		t.Fatalf("expected demo cloudfront OAC cleared, got %v", err)
	}
	if _, err := store.GetDistribution(ctx, "E0DEMOCF00001"); err != state.ErrCloudFrontDistributionNotFound {
		t.Fatalf("expected demo cloudfront distribution cleared, got %v", err)
	}
	if _, err := store.GetParameter(ctx, "/app/demo/api-url"); err != state.ErrParameterNotFound {
		t.Fatalf("expected ErrParameterNotFound, got %v", err)
	}
}
