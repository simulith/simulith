package cognito

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	cognitosrp "github.com/alexrudd/cognito-srp/v4"
	"github.com/aws/aws-sdk-go-v2/aws"
	cip "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "user-pool-client-lifecycle", run: scenarioUserPoolClientLifecycle},
	{name: "admin-auth-jwks", run: scenarioAdminAuthJWKS},
	{name: "public-auth-groups-domain", run: scenarioPublicAuthGroupsDomain},
	{name: "user-pool-tags", run: scenarioUserPoolTags},
	{name: "admin-pool-client-depth", run: scenarioAdminPoolClientDepth},
}

func scenarioUserPoolTags(env *env) error {
	name := env.poolName("tags")
	simPool, err := env.sim.CreateUserPool(env.ctx, &cip.CreateUserPoolInput{PoolName: aws.String(name)})
	if err != nil {
		return fmt.Errorf("simulith create user pool: %w", err)
	}
	if simPool.UserPool == nil {
		return fmt.Errorf("simulith: empty user pool")
	}
	simPoolID := aws.ToString(simPool.UserPool.Id)
	simArn := aws.ToString(simPool.UserPool.Arn)
	defer func() {
		if simPoolID != "" {
			_, _ = env.sim.DeleteUserPool(env.ctx, &cip.DeleteUserPoolInput{UserPoolId: aws.String(simPoolID)})
		}
	}()
	if simPoolID == "" || simArn == "" {
		return fmt.Errorf("simulith: missing pool id or arn")
	}
	if err := assertUserPoolTags(env.ctx, env.sim, simArn); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	if _, err := env.sim.DeleteUserPool(env.ctx, &cip.DeleteUserPoolInput{UserPoolId: aws.String(simPoolID)}); err != nil {
		return fmt.Errorf("simulith delete user pool: %w", err)
	}
	simPoolID = ""

	if env.skipAWS {
		return nil
	}
	var awsPoolID string
	defer func() {
		if awsPoolID != "" {
			env.cleanupAWSPool(awsPoolID)
		}
	}()
	awsPool, err := env.aws.CreateUserPool(env.ctx, &cip.CreateUserPoolInput{PoolName: aws.String(name)})
	if err != nil {
		return fmt.Errorf("aws create user pool: %w", err)
	}
	if awsPool.UserPool == nil {
		return fmt.Errorf("aws: empty user pool")
	}
	awsPoolID = aws.ToString(awsPool.UserPool.Id)
	env.registerAWSPool(awsPoolID)
	if err := assertUserPoolTags(env.ctx, env.aws, aws.ToString(awsPool.UserPool.Arn)); err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	if _, err := env.aws.DeleteUserPool(env.ctx, &cip.DeleteUserPoolInput{UserPoolId: aws.String(awsPoolID)}); err != nil {
		return fmt.Errorf("aws delete user pool: %w", err)
	}
	env.untrackAWSPool(awsPoolID)
	awsPoolID = ""
	return nil
}

func scenarioAdminPoolClientDepth(env *env) error {
	name := env.poolName("depth")
	simPoolID, err := runAdminPoolClientDepth(env.ctx, env.sim, name)
	if err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	if simPoolID != "" {
		if _, err := env.sim.DeleteUserPool(env.ctx, &cip.DeleteUserPoolInput{UserPoolId: aws.String(simPoolID)}); err != nil {
			return fmt.Errorf("simulith delete user pool: %w", err)
		}
		simPoolID = ""
	}
	if env.skipAWS {
		return nil
	}
	var awsPoolID string
	defer func() {
		if awsPoolID != "" {
			env.cleanupAWSPool(awsPoolID)
		}
	}()
	awsPoolID, err = runAdminPoolClientDepth(env.ctx, env.aws, name)
	if err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	if awsPoolID != "" {
		env.registerAWSPool(awsPoolID)
		if _, err := env.aws.DeleteUserPool(env.ctx, &cip.DeleteUserPoolInput{UserPoolId: aws.String(awsPoolID)}); err != nil {
			return fmt.Errorf("aws delete user pool: %w", err)
		}
		env.untrackAWSPool(awsPoolID)
		awsPoolID = ""
	}
	return nil
}

func runAdminPoolClientDepth(ctx context.Context, client *cip.Client, poolName string) (poolID string, err error) {
	const username = "depth-user"
	clientName := poolName + "-app"

	created, err := client.CreateUserPool(ctx, &cip.CreateUserPoolInput{
		PoolName: aws.String(poolName),
		Schema: []types.SchemaAttributeType{
			{
				Name:              aws.String("email"),
				AttributeDataType: types.AttributeDataTypeString,
				Mutable:           aws.Bool(true),
				Required:          aws.Bool(true),
			},
		},
	})
	if err != nil {
		return "", fmt.Errorf("create user pool: %w", err)
	}
	poolID = aws.ToString(created.UserPool.Id)
	if poolID == "" {
		return "", fmt.Errorf("empty user pool id")
	}

	if _, err := client.UpdateUserPool(ctx, &cip.UpdateUserPoolInput{
		UserPoolId: aws.String(poolID),
		Policies: &types.UserPoolPolicyType{
			PasswordPolicy: &types.PasswordPolicyType{
				MinimumLength: aws.Int32(12),
			},
		},
	}); err != nil {
		return poolID, fmt.Errorf("update user pool: %w", err)
	}
	descPool, err := client.DescribeUserPool(ctx, &cip.DescribeUserPoolInput{UserPoolId: aws.String(poolID)})
	if err != nil {
		return poolID, fmt.Errorf("describe user pool after update: %w", err)
	}
	if descPool.UserPool == nil || descPool.UserPool.Policies == nil ||
		descPool.UserPool.Policies.PasswordPolicy == nil ||
		aws.ToInt32(descPool.UserPool.Policies.PasswordPolicy.MinimumLength) != 12 {
		return poolID, fmt.Errorf("password policy minimum length not 12")
	}

	clientOut, err := client.CreateUserPoolClient(ctx, &cip.CreateUserPoolClientInput{
		UserPoolId: aws.String(poolID),
		ClientName: aws.String(clientName),
		ExplicitAuthFlows: []types.ExplicitAuthFlowsType{
			types.ExplicitAuthFlowsTypeAllowAdminUserPasswordAuth,
		},
	})
	if err != nil {
		return poolID, fmt.Errorf("create user pool client: %w", err)
	}
	clientID := aws.ToString(clientOut.UserPoolClient.ClientId)
	if clientID == "" {
		return poolID, fmt.Errorf("empty client id")
	}

	if _, err := client.DescribeUserPoolClient(ctx, &cip.DescribeUserPoolClientInput{
		UserPoolId: aws.String(poolID),
		ClientId:   aws.String(clientID),
	}); err != nil {
		return poolID, fmt.Errorf("describe user pool client: %w", err)
	}

	prevent := types.PreventUserExistenceErrorTypesEnabled
	if _, err := client.UpdateUserPoolClient(ctx, &cip.UpdateUserPoolClientInput{
		UserPoolId:                 aws.String(poolID),
		ClientId:                   aws.String(clientID),
		PreventUserExistenceErrors: prevent,
	}); err != nil {
		return poolID, fmt.Errorf("update user pool client: %w", err)
	}
	descClient, err := client.DescribeUserPoolClient(ctx, &cip.DescribeUserPoolClientInput{
		UserPoolId: aws.String(poolID),
		ClientId:   aws.String(clientID),
	})
	if err != nil {
		return poolID, fmt.Errorf("describe user pool client after update: %w", err)
	}
	if descClient.UserPoolClient == nil ||
		descClient.UserPoolClient.PreventUserExistenceErrors != types.PreventUserExistenceErrorTypesEnabled {
		return poolID, fmt.Errorf("PreventUserExistenceErrors not ENABLED")
	}

	if _, err := client.AdminCreateUser(ctx, &cip.AdminCreateUserInput{
		UserPoolId:     aws.String(poolID),
		Username:       aws.String(username),
		MessageAction:  types.MessageActionTypeSuppress,
		UserAttributes: []types.AttributeType{{Name: aws.String("email"), Value: aws.String("depth@example.com")}},
	}); err != nil {
		return poolID, fmt.Errorf("admin create user: %w", err)
	}
	if _, err := client.AdminSetUserPassword(ctx, &cip.AdminSetUserPasswordInput{
		UserPoolId: aws.String(poolID),
		Username:   aws.String(username),
		Password:   aws.String("Secret123!456"),
		Permanent:  true,
	}); err != nil {
		return poolID, fmt.Errorf("admin set user password: %w", err)
	}

	if _, err := client.AdminDisableUser(ctx, &cip.AdminDisableUserInput{
		UserPoolId: aws.String(poolID),
		Username:   aws.String(username),
	}); err != nil {
		return poolID, fmt.Errorf("admin disable user: %w", err)
	}
	disabled, err := client.AdminGetUser(ctx, &cip.AdminGetUserInput{
		UserPoolId: aws.String(poolID),
		Username:   aws.String(username),
	})
	if err != nil {
		return poolID, fmt.Errorf("admin get user (disabled): %w", err)
	}
	if disabled.Enabled {
		return poolID, fmt.Errorf("expected user disabled")
	}

	if _, err := client.AdminEnableUser(ctx, &cip.AdminEnableUserInput{
		UserPoolId: aws.String(poolID),
		Username:   aws.String(username),
	}); err != nil {
		return poolID, fmt.Errorf("admin enable user: %w", err)
	}
	enabled, err := client.AdminGetUser(ctx, &cip.AdminGetUserInput{
		UserPoolId: aws.String(poolID),
		Username:   aws.String(username),
	})
	if err != nil {
		return poolID, fmt.Errorf("admin get user (enabled): %w", err)
	}
	if !enabled.Enabled {
		return poolID, fmt.Errorf("expected user enabled")
	}

	if _, err := client.SetUserPoolMfaConfig(ctx, &cip.SetUserPoolMfaConfigInput{
		UserPoolId:        aws.String(poolID),
		MfaConfiguration:  types.UserPoolMfaTypeOptional,
		SoftwareTokenMfaConfiguration: &types.SoftwareTokenMfaConfigType{
			Enabled: true,
		},
	}); err != nil {
		return poolID, fmt.Errorf("set user pool mfa config: %w", err)
	}
	mfaOut, err := client.GetUserPoolMfaConfig(ctx, &cip.GetUserPoolMfaConfigInput{UserPoolId: aws.String(poolID)})
	if err != nil {
		return poolID, fmt.Errorf("get user pool mfa config: %w", err)
	}
	if mfaOut.MfaConfiguration != types.UserPoolMfaTypeOptional {
		return poolID, fmt.Errorf("unexpected MFA config: %v", mfaOut.MfaConfiguration)
	}

	if _, err := client.AddCustomAttributes(ctx, &cip.AddCustomAttributesInput{
		UserPoolId: aws.String(poolID),
		CustomAttributes: []types.SchemaAttributeType{
			{
				Name:              aws.String("dept"),
				AttributeDataType: types.AttributeDataTypeString,
				Mutable:           aws.Bool(true),
			},
		},
	}); err != nil {
		return poolID, fmt.Errorf("add custom attributes: %w", err)
	}
	afterSchema, err := client.DescribeUserPool(ctx, &cip.DescribeUserPoolInput{UserPoolId: aws.String(poolID)})
	if err != nil {
		return poolID, fmt.Errorf("describe user pool after schema: %w", err)
	}
	if !schemaHasName(afterSchema.UserPool.SchemaAttributes, "custom:dept") {
		return poolID, fmt.Errorf("custom:dept missing from schema")
	}

	users, err := client.ListUsers(ctx, &cip.ListUsersInput{UserPoolId: aws.String(poolID)})
	if err != nil {
		return poolID, fmt.Errorf("list users: %w", err)
	}
	if len(users.Users) != 1 || aws.ToString(users.Users[0].Username) != username {
		return poolID, fmt.Errorf("list users: expected %q, got %d users", username, len(users.Users))
	}

	return poolID, nil
}

func schemaHasName(attrs []types.SchemaAttributeType, want string) bool {
	for _, a := range attrs {
		if aws.ToString(a.Name) == want {
			return true
		}
	}
	return false
}

func assertUserPoolTags(ctx context.Context, client *cip.Client, arn string) error {
	if _, err := client.TagResource(ctx, &cip.TagResourceInput{
		ResourceArn: aws.String(arn),
		Tags:        map[string]string{"Environment": "dev", "ManagedBy": "terraform"},
	}); err != nil {
		return fmt.Errorf("tag resource: %w", err)
	}
	listed, err := client.ListTagsForResource(ctx, &cip.ListTagsForResourceInput{
		ResourceArn: aws.String(arn),
	})
	if err != nil {
		return fmt.Errorf("list tags: %w", err)
	}
	if listed.Tags["Environment"] != "dev" || listed.Tags["ManagedBy"] != "terraform" {
		return fmt.Errorf("unexpected tags: %v", listed.Tags)
	}
	if _, err := client.UntagResource(ctx, &cip.UntagResourceInput{
		ResourceArn: aws.String(arn),
		TagKeys:     []string{"ManagedBy"},
	}); err != nil {
		return fmt.Errorf("untag resource: %w", err)
	}
	after, err := client.ListTagsForResource(ctx, &cip.ListTagsForResourceInput{
		ResourceArn: aws.String(arn),
	})
	if err != nil {
		return fmt.Errorf("list tags after untag: %w", err)
	}
	if after.Tags["Environment"] != "dev" {
		return fmt.Errorf("expected Environment tag retained: %v", after.Tags)
	}
	if _, ok := after.Tags["ManagedBy"]; ok {
		return fmt.Errorf("ManagedBy should be removed: %v", after.Tags)
	}
	return nil
}

func scenarioUserPoolClientLifecycle(env *env) error {
	name := env.poolName("pool")
	var awsPoolID string
	defer func() {
		if awsPoolID != "" {
			env.cleanupAWSPool(awsPoolID)
		}
	}()

	createPoolIn := &cip.CreateUserPoolInput{PoolName: aws.String(name)}
	simCreate, err := env.sim.CreateUserPool(env.ctx, createPoolIn)
	if err != nil {
		return fmt.Errorf("simulith create user pool: %w", err)
	}
	simPoolID := aws.ToString(simCreate.UserPool.Id)
	if simPoolID == "" {
		return fmt.Errorf("simulith: empty user pool id")
	}
	if aws.ToString(simCreate.UserPool.Name) != name {
		return fmt.Errorf("simulith: pool name mismatch")
	}

	simDescribe, err := env.sim.DescribeUserPool(env.ctx, &cip.DescribeUserPoolInput{
		UserPoolId: aws.String(simPoolID),
	})
	if err != nil {
		return fmt.Errorf("simulith describe user pool: %w", err)
	}

	clientName := name + "-client"
	simClient, err := env.sim.CreateUserPoolClient(env.ctx, &cip.CreateUserPoolClientInput{
		UserPoolId: aws.String(simPoolID),
		ClientName: aws.String(clientName),
		ExplicitAuthFlows: []types.ExplicitAuthFlowsType{
			types.ExplicitAuthFlowsTypeAllowAdminUserPasswordAuth,
			types.ExplicitAuthFlowsTypeAllowRefreshTokenAuth,
		},
	})
	if err != nil {
		return fmt.Errorf("simulith create user pool client: %w", err)
	}
	simClientID := aws.ToString(simClient.UserPoolClient.ClientId)
	if simClientID == "" {
		return fmt.Errorf("simulith: empty client id")
	}

	simListClients, err := env.sim.ListUserPoolClients(env.ctx, &cip.ListUserPoolClientsInput{
		UserPoolId: aws.String(simPoolID),
	})
	if err != nil {
		return fmt.Errorf("simulith list user pool clients: %w", err)
	}
	if !clientInList(simListClients.UserPoolClients, simClientID) {
		return fmt.Errorf("simulith: client %q not in list", simClientID)
	}

	if _, err := env.sim.DeleteUserPoolClient(env.ctx, &cip.DeleteUserPoolClientInput{
		UserPoolId: aws.String(simPoolID),
		ClientId:   aws.String(simClientID),
	}); err != nil {
		return fmt.Errorf("simulith delete user pool client: %w", err)
	}
	if _, err := env.sim.DeleteUserPool(env.ctx, &cip.DeleteUserPoolInput{
		UserPoolId: aws.String(simPoolID),
	}); err != nil {
		return fmt.Errorf("simulith delete user pool: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	awsCreate, err := env.aws.CreateUserPool(env.ctx, createPoolIn)
	if err != nil {
		return fmt.Errorf("aws create user pool: %w", err)
	}
	awsPoolID = aws.ToString(awsCreate.UserPool.Id)
	env.registerAWSPool(awsPoolID)
	if err := compareOutputs(awsCreate, simCreate); err != nil {
		return err
	}

	awsDescribe, err := env.aws.DescribeUserPool(env.ctx, &cip.DescribeUserPoolInput{
		UserPoolId: aws.String(awsPoolID),
	})
	if err != nil {
		return fmt.Errorf("aws describe user pool: %w", err)
	}
	if err := compareOutputs(awsDescribe, simDescribe); err != nil {
		return err
	}

	awsClient, err := env.aws.CreateUserPoolClient(env.ctx, &cip.CreateUserPoolClientInput{
		UserPoolId: aws.String(awsPoolID),
		ClientName: aws.String(clientName),
		ExplicitAuthFlows: []types.ExplicitAuthFlowsType{
			types.ExplicitAuthFlowsTypeAllowAdminUserPasswordAuth,
			types.ExplicitAuthFlowsTypeAllowRefreshTokenAuth,
		},
	})
	if err != nil {
		return fmt.Errorf("aws create user pool client: %w", err)
	}
	if err := compareOutputs(awsClient, simClient); err != nil {
		return err
	}
	awsClientID := aws.ToString(awsClient.UserPoolClient.ClientId)

	if _, err := env.aws.DeleteUserPoolClient(env.ctx, &cip.DeleteUserPoolClientInput{
		UserPoolId: aws.String(awsPoolID),
		ClientId:   aws.String(awsClientID),
	}); err != nil {
		return fmt.Errorf("aws delete user pool client: %w", err)
	}
	if _, err := env.aws.DeleteUserPool(env.ctx, &cip.DeleteUserPoolInput{
		UserPoolId: aws.String(awsPoolID),
	}); err != nil {
		return fmt.Errorf("aws delete user pool: %w", err)
	}
	env.untrackAWSPool(awsPoolID)
	awsPoolID = ""
	return nil
}

func scenarioAdminAuthJWKS(env *env) error {
	name := env.poolName("auth")
	var awsPoolID string
	defer func() {
		if awsPoolID != "" {
			env.cleanupAWSPool(awsPoolID)
		}
	}()

	password := "Secret123!"
	username := "alice"

	simPool, err := env.sim.CreateUserPool(env.ctx, &cip.CreateUserPoolInput{PoolName: aws.String(name)})
	if err != nil {
		return fmt.Errorf("simulith create user pool: %w", err)
	}
	simPoolID := aws.ToString(simPool.UserPool.Id)

	simClientOut, err := env.sim.CreateUserPoolClient(env.ctx, &cip.CreateUserPoolClientInput{
		UserPoolId: aws.String(simPoolID),
		ClientName: aws.String(name + "-app"),
		ExplicitAuthFlows: []types.ExplicitAuthFlowsType{
			types.ExplicitAuthFlowsTypeAllowAdminUserPasswordAuth,
			types.ExplicitAuthFlowsTypeAllowRefreshTokenAuth,
		},
	})
	if err != nil {
		return fmt.Errorf("simulith create user pool client: %w", err)
	}
	simClientID := aws.ToString(simClientOut.UserPoolClient.ClientId)

	if _, err := env.sim.AdminCreateUser(env.ctx, &cip.AdminCreateUserInput{
		UserPoolId: aws.String(simPoolID),
		Username:   aws.String(username),
		UserAttributes: []types.AttributeType{
			{Name: aws.String("email"), Value: aws.String("alice@example.com")},
		},
		MessageAction: types.MessageActionTypeSuppress,
	}); err != nil {
		return fmt.Errorf("simulith admin create user: %w", err)
	}

	if _, err := env.sim.AdminSetUserPassword(env.ctx, &cip.AdminSetUserPasswordInput{
		UserPoolId: aws.String(simPoolID),
		Username:   aws.String(username),
		Password:   aws.String(password),
		Permanent:  true,
	}); err != nil {
		return fmt.Errorf("simulith admin set user password: %w", err)
	}

	simAuth, err := env.sim.AdminInitiateAuth(env.ctx, &cip.AdminInitiateAuthInput{
		UserPoolId: aws.String(simPoolID),
		ClientId:   aws.String(simClientID),
		AuthFlow:   types.AuthFlowTypeAdminUserPasswordAuth,
		AuthParameters: map[string]string{
			"USERNAME": username,
			"PASSWORD": password,
		},
	})
	if err != nil {
		return fmt.Errorf("simulith admin initiate auth: %w", err)
	}
	if simAuth.AuthenticationResult == nil || aws.ToString(simAuth.AuthenticationResult.AccessToken) == "" {
		return fmt.Errorf("simulith: missing access token")
	}

	if err := fetchAndCheckJWKS(env.endpoint, simPoolID); err != nil {
		return err
	}

	if _, err := env.sim.DeleteUserPool(env.ctx, &cip.DeleteUserPoolInput{
		UserPoolId: aws.String(simPoolID),
	}); err != nil {
		return fmt.Errorf("simulith delete user pool: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	awsPool, err := env.aws.CreateUserPool(env.ctx, &cip.CreateUserPoolInput{PoolName: aws.String(name)})
	if err != nil {
		return fmt.Errorf("aws create user pool: %w", err)
	}
	awsPoolID = aws.ToString(awsPool.UserPool.Id)
	env.registerAWSPool(awsPoolID)

	awsClientOut, err := env.aws.CreateUserPoolClient(env.ctx, &cip.CreateUserPoolClientInput{
		UserPoolId: aws.String(awsPoolID),
		ClientName: aws.String(name + "-app"),
		ExplicitAuthFlows: []types.ExplicitAuthFlowsType{
			types.ExplicitAuthFlowsTypeAllowAdminUserPasswordAuth,
			types.ExplicitAuthFlowsTypeAllowRefreshTokenAuth,
		},
	})
	if err != nil {
		return fmt.Errorf("aws create user pool client: %w", err)
	}
	awsClientID := aws.ToString(awsClientOut.UserPoolClient.ClientId)

	if _, err := env.aws.AdminCreateUser(env.ctx, &cip.AdminCreateUserInput{
		UserPoolId: aws.String(awsPoolID),
		Username:   aws.String(username),
		UserAttributes: []types.AttributeType{
			{Name: aws.String("email"), Value: aws.String("alice@example.com")},
		},
		MessageAction: types.MessageActionTypeSuppress,
	}); err != nil {
		return fmt.Errorf("aws admin create user: %w", err)
	}
	if _, err := env.aws.AdminSetUserPassword(env.ctx, &cip.AdminSetUserPasswordInput{
		UserPoolId: aws.String(awsPoolID),
		Username:   aws.String(username),
		Password:   aws.String(password),
		Permanent:  true,
	}); err != nil {
		return fmt.Errorf("aws admin set user password: %w", err)
	}

	awsAuth, err := env.aws.AdminInitiateAuth(env.ctx, &cip.AdminInitiateAuthInput{
		UserPoolId: aws.String(awsPoolID),
		ClientId:   aws.String(awsClientID),
		AuthFlow:   types.AuthFlowTypeAdminUserPasswordAuth,
		AuthParameters: map[string]string{
			"USERNAME": username,
			"PASSWORD": password,
		},
	})
	if err != nil {
		return fmt.Errorf("aws admin initiate auth: %w", err)
	}
	if err := compareOutputs(awsAuth, simAuth); err != nil {
		return err
	}

	if _, err := env.aws.AdminDeleteUser(env.ctx, &cip.AdminDeleteUserInput{
		UserPoolId: aws.String(awsPoolID),
		Username:   aws.String(username),
	}); err != nil {
		return fmt.Errorf("aws admin delete user: %w", err)
	}
	if _, err := env.aws.DeleteUserPoolClient(env.ctx, &cip.DeleteUserPoolClientInput{
		UserPoolId: aws.String(awsPoolID),
		ClientId:   aws.String(awsClientID),
	}); err != nil {
		return fmt.Errorf("aws delete user pool client: %w", err)
	}
	if _, err := env.aws.DeleteUserPool(env.ctx, &cip.DeleteUserPoolInput{
		UserPoolId: aws.String(awsPoolID),
	}); err != nil {
		return fmt.Errorf("aws delete user pool: %w", err)
	}
	env.untrackAWSPool(awsPoolID)
	awsPoolID = ""
	return nil
}

func fetchAndCheckJWKS(endpoint, poolID string) error {
	base := strings.TrimRight(endpoint, "/")
	url := fmt.Sprintf("%s/%s/.well-known/jwks.json", base, poolID)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("jwks get: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("jwks status %d: %s", resp.StatusCode, string(body))
	}
	var doc struct {
		Keys []map[string]any `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return fmt.Errorf("jwks decode: %w", err)
	}
	if len(doc.Keys) == 0 {
		return fmt.Errorf("jwks: expected at least one key")
	}
	return nil
}

func scenarioPublicAuthGroupsDomain(env *env) error {
	// Confirmation codes are delivered to the local SES outbox. Real AWS sends
	// email, so this scenario exercises Simulith only.
	name := env.poolName("public")
	email := strings.ReplaceAll(name, "simulith-verify-", "u") + "@example.com"
	username := email
	const signupPassword = "Secret123!"
	const changedPassword = "NewSecret123!"
	const resetPassword = "ResetSecret123!"

	var simPoolID string
	defer func() {
		if simPoolID != "" {
			_, _ = env.sim.DeleteUserPool(env.ctx, &cip.DeleteUserPoolInput{UserPoolId: aws.String(simPoolID)})
		}
	}()

	simCreate, err := env.sim.CreateUserPool(env.ctx, &cip.CreateUserPoolInput{PoolName: aws.String(name)})
	if err != nil {
		return fmt.Errorf("simulith create user pool: %w", err)
	}
	simPoolID = aws.ToString(simCreate.UserPool.Id)
	if simPoolID == "" {
		return fmt.Errorf("simulith: empty user pool id")
	}

	listed, err := env.sim.ListUserPools(env.ctx, &cip.ListUserPoolsInput{MaxResults: aws.Int32(60)})
	if err != nil {
		return fmt.Errorf("simulith list user pools: %w", err)
	}
	if !poolNamed(listed.UserPools, name) {
		return fmt.Errorf("simulith: pool %q not in ListUserPools", name)
	}

	simClient, err := env.sim.CreateUserPoolClient(env.ctx, &cip.CreateUserPoolClientInput{
		UserPoolId: aws.String(simPoolID),
		ClientName: aws.String(name + "-app"),
		ExplicitAuthFlows: []types.ExplicitAuthFlowsType{
			types.ExplicitAuthFlowsTypeAllowUserPasswordAuth,
			types.ExplicitAuthFlowsTypeAllowUserSrpAuth,
		},
	})
	if err != nil {
		return fmt.Errorf("simulith create user pool client: %w", err)
	}
	clientID := aws.ToString(simClient.UserPoolClient.ClientId)
	if clientID == "" {
		return fmt.Errorf("simulith: empty client id")
	}

	const groupName = "editors"
	if _, err := env.sim.CreateGroup(env.ctx, &cip.CreateGroupInput{
		UserPoolId:  aws.String(simPoolID),
		GroupName:   aws.String(groupName),
		Description: aws.String("public auth scenario"),
	}); err != nil {
		return fmt.Errorf("simulith create group: %w", err)
	}
	gotGroup, err := env.sim.GetGroup(env.ctx, &cip.GetGroupInput{
		UserPoolId: aws.String(simPoolID),
		GroupName:  aws.String(groupName),
	})
	if err != nil {
		return fmt.Errorf("simulith get group: %w", err)
	}
	if gotGroup.Group == nil || aws.ToString(gotGroup.Group.GroupName) != groupName {
		return fmt.Errorf("simulith: get group name mismatch")
	}
	groups, err := env.sim.ListGroups(env.ctx, &cip.ListGroupsInput{UserPoolId: aws.String(simPoolID)})
	if err != nil {
		return fmt.Errorf("simulith list groups: %w", err)
	}
	if !groupInList(groups.Groups, groupName) {
		return fmt.Errorf("simulith: group %q not in list", groupName)
	}
	if _, err := env.sim.DeleteGroup(env.ctx, &cip.DeleteGroupInput{
		UserPoolId: aws.String(simPoolID),
		GroupName:  aws.String(groupName),
	}); err != nil {
		return fmt.Errorf("simulith delete group: %w", err)
	}

	domain := domainPrefix(env.namePrefix)
	if _, err := env.sim.CreateUserPoolDomain(env.ctx, &cip.CreateUserPoolDomainInput{
		UserPoolId: aws.String(simPoolID),
		Domain:     aws.String(domain),
	}); err != nil {
		return fmt.Errorf("simulith create user pool domain: %w", err)
	}
	described, err := env.sim.DescribeUserPoolDomain(env.ctx, &cip.DescribeUserPoolDomainInput{
		Domain: aws.String(domain),
	})
	if err != nil {
		return fmt.Errorf("simulith describe user pool domain: %w", err)
	}
	if described.DomainDescription == nil || aws.ToString(described.DomainDescription.Domain) != domain {
		return fmt.Errorf("simulith: domain description mismatch")
	}
	if _, err := env.sim.DeleteUserPoolDomain(env.ctx, &cip.DeleteUserPoolDomainInput{
		UserPoolId: aws.String(simPoolID),
		Domain:     aws.String(domain),
	}); err != nil {
		return fmt.Errorf("simulith delete user pool domain: %w", err)
	}

	signUp, err := env.sim.SignUp(env.ctx, &cip.SignUpInput{
		ClientId: aws.String(clientID),
		Username: aws.String(username),
		Password: aws.String(signupPassword),
		UserAttributes: []types.AttributeType{
			{Name: aws.String("email"), Value: aws.String(email)},
		},
	})
	if err != nil {
		return fmt.Errorf("simulith sign up: %w", err)
	}
	if signUp.UserConfirmed {
		return fmt.Errorf("simulith: expected unconfirmed sign up")
	}
	code, err := env.outboxCode(email, "verification code")
	if err != nil {
		return err
	}
	if _, err := env.sim.ConfirmSignUp(env.ctx, &cip.ConfirmSignUpInput{
		ClientId:         aws.String(clientID),
		Username:         aws.String(username),
		ConfirmationCode: aws.String(code),
	}); err != nil {
		return fmt.Errorf("simulith confirm sign up: %w", err)
	}

	passwordAuth, err := env.passwordAuth(clientID, username, signupPassword)
	if err != nil {
		return err
	}
	access := aws.ToString(passwordAuth.AuthenticationResult.AccessToken)
	if err := env.srpAuth(simPoolID, clientID, username, signupPassword); err != nil {
		return err
	}

	if _, err := env.sim.ChangePassword(env.ctx, &cip.ChangePasswordInput{
		AccessToken:      aws.String(access),
		PreviousPassword: aws.String(signupPassword),
		ProposedPassword: aws.String(changedPassword),
	}); err != nil {
		return fmt.Errorf("simulith change password: %w", err)
	}
	if _, err := env.passwordAuth(clientID, username, changedPassword); err != nil {
		return fmt.Errorf("after change password: %w", err)
	}

	if _, err := env.sim.ForgotPassword(env.ctx, &cip.ForgotPasswordInput{
		ClientId: aws.String(clientID),
		Username: aws.String(username),
	}); err != nil {
		return fmt.Errorf("simulith forgot password: %w", err)
	}
	resetCode, err := env.outboxCode(email, "password reset code")
	if err != nil {
		return err
	}
	if _, err := env.sim.ConfirmForgotPassword(env.ctx, &cip.ConfirmForgotPasswordInput{
		ClientId:         aws.String(clientID),
		Username:         aws.String(username),
		ConfirmationCode: aws.String(resetCode),
		Password:         aws.String(resetPassword),
	}); err != nil {
		return fmt.Errorf("simulith confirm forgot password: %w", err)
	}
	if _, err := env.passwordAuth(clientID, username, resetPassword); err != nil {
		return fmt.Errorf("after confirm forgot password: %w", err)
	}

	if _, err := env.sim.DeleteUserPool(env.ctx, &cip.DeleteUserPoolInput{UserPoolId: aws.String(simPoolID)}); err != nil {
		return fmt.Errorf("simulith delete user pool: %w", err)
	}
	simPoolID = ""
	return nil
}

func (env *env) passwordAuth(clientID, username, password string) (*cip.InitiateAuthOutput, error) {
	out, err := env.sim.InitiateAuth(env.ctx, &cip.InitiateAuthInput{
		ClientId: aws.String(clientID),
		AuthFlow: types.AuthFlowTypeUserPasswordAuth,
		AuthParameters: map[string]string{
			"USERNAME": username,
			"PASSWORD": password,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("simulith initiate auth: %w", err)
	}
	if out.AuthenticationResult == nil || aws.ToString(out.AuthenticationResult.AccessToken) == "" {
		return nil, fmt.Errorf("simulith: missing access token")
	}
	return out, nil
}

func (env *env) srpAuth(poolID, clientID, username, password string) error {
	csrp, err := cognitosrp.NewCognitoSRP(username, password, poolID, clientID, nil)
	if err != nil {
		return fmt.Errorf("srp: %w", err)
	}
	init, err := env.sim.InitiateAuth(env.ctx, &cip.InitiateAuthInput{
		ClientId:       aws.String(clientID),
		AuthFlow:       types.AuthFlowTypeUserSrpAuth,
		AuthParameters: csrp.GetAuthParams(),
	})
	if err != nil {
		return fmt.Errorf("simulith initiate auth srp: %w", err)
	}
	if init.ChallengeName != types.ChallengeNameTypePasswordVerifier || aws.ToString(init.Session) == "" {
		return fmt.Errorf("simulith: expected PASSWORD_VERIFIER challenge")
	}
	responses, err := csrp.PasswordVerifierChallenge(init.ChallengeParameters, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("srp challenge: %w", err)
	}
	responded, err := env.sim.RespondToAuthChallenge(env.ctx, &cip.RespondToAuthChallengeInput{
		ClientId:           aws.String(clientID),
		ChallengeName:      types.ChallengeNameTypePasswordVerifier,
		Session:            init.Session,
		ChallengeResponses: responses,
	})
	if err != nil {
		return fmt.Errorf("simulith respond to auth challenge: %w", err)
	}
	if responded.AuthenticationResult == nil || aws.ToString(responded.AuthenticationResult.AccessToken) == "" {
		return fmt.Errorf("simulith: missing access token after challenge")
	}
	return nil
}

var outboxCodeRE = regexp.MustCompile(`code is (\d{6})`)

func (env *env) outboxCode(email, subjectPart string) (string, error) {
	endpoint := strings.TrimRight(env.endpoint, "/") + "/_simulith/v1/ses/outbox?limit=50"
	req, err := http.NewRequestWithContext(env.ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("ses outbox: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return "", fmt.Errorf("ses outbox read: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ses outbox status %d: %s", res.StatusCode, body)
	}
	var payload struct {
		Messages []struct {
			Destinations []string `json:"destinations"`
			Subject      string   `json:"subject"`
			TextBody     string   `json:"textBody"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("ses outbox json: %w", err)
	}
	for _, msg := range payload.Messages {
		if !strings.Contains(strings.ToLower(msg.Subject), subjectPart) {
			continue
		}
		if !containsString(msg.Destinations, email) {
			continue
		}
		m := outboxCodeRE.FindStringSubmatch(msg.TextBody)
		if m != nil {
			return m[1], nil
		}
	}
	return "", fmt.Errorf("ses outbox: no %s for %s", subjectPart, email)
}

func domainPrefix(namePrefix string) string {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, namePrefix)
	if digits == "" {
		digits = "1"
	}
	return "sv" + digits
}

func poolNamed(list []types.UserPoolDescriptionType, name string) bool {
	for _, p := range list {
		if aws.ToString(p.Name) == name {
			return true
		}
	}
	return false
}

func groupInList(list []types.GroupType, name string) bool {
	for _, g := range list {
		if aws.ToString(g.GroupName) == name {
			return true
		}
	}
	return false
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func clientInList(list []types.UserPoolClientDescription, id string) bool {
	for _, c := range list {
		if aws.ToString(c.ClientId) == id {
			return true
		}
	}
	return false
}

func (env *env) cleanupAWSPool(id string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil || id == "" {
		return
	}
	// Best-effort: list/delete users and clients then pool.
	users, err := env.aws.ListUsers(env.ctx, &cip.ListUsersInput{UserPoolId: aws.String(id)})
	if err == nil {
		for _, u := range users.Users {
			_, _ = env.aws.AdminDeleteUser(env.ctx, &cip.AdminDeleteUserInput{
				UserPoolId: aws.String(id),
				Username:   u.Username,
			})
		}
	}
	clients, err := env.aws.ListUserPoolClients(env.ctx, &cip.ListUserPoolClientsInput{UserPoolId: aws.String(id)})
	if err == nil {
		for _, c := range clients.UserPoolClients {
			_, _ = env.aws.DeleteUserPoolClient(env.ctx, &cip.DeleteUserPoolClientInput{
				UserPoolId: aws.String(id),
				ClientId:   c.ClientId,
			})
		}
	}
	_, err = env.aws.DeleteUserPool(env.ctx, &cip.DeleteUserPoolInput{UserPoolId: aws.String(id)})
	if err != nil {
		fmt.Fprintf(env.output, "  warn: could not delete AWS user pool %q: %v\n", id, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, id)
		}
		return
	}
	env.untrackAWSPool(id)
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
	ok, diff, detail := compare.EqualCognitoWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
