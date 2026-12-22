package iam

import (
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsiam "github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/aws/smithy-go"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "rds-proxy-role-lifecycle", run: scenarioRDSProxyRoleLifecycle},
	{name: "managed-policy-get", run: scenarioManagedPolicyGet},
	{name: "role-inline-policy", run: scenarioRoleInlinePolicy},
	{name: "list-roles-after-create", run: scenarioListRolesAfterCreate},
	{name: "policy-tags-lifecycle", run: scenarioPolicyTagsLifecycle},
	{name: "role-tags-lifecycle", run: scenarioRoleTagsLifecycle},
	{name: "missing-role", run: scenarioMissingRole},
}

func scenarioMissingRole(env *env) error {
	name := env.resourceName("missing-role")
	input := &awsiam.GetRoleInput{RoleName: aws.String(name)}
	_, simErr := env.sim.GetRole(env.ctx, input)
	if err := requireAPICode(simErr, "NoSuchEntity"); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	_, awsErr := env.aws.GetRole(env.ctx, input)
	if err := requireAPICode(awsErr, "NoSuchEntity"); err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	return nil
}

func requireAPICode(err error, code string) error {
	var apiErr smithy.APIError
	if err == nil || !errors.As(err, &apiErr) || apiErr.ErrorCode() != code {
		return fmt.Errorf("expected %s, got %v", code, err)
	}
	return nil
}

const rdsProxyAssumeRoleDoc = `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"rds.amazonaws.com"},"Action":"sts:AssumeRole"}]}`

func rdsProxyPolicyDoc() string {
	return `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":["secretsmanager:GetSecretValue","kms:Decrypt"],"Resource":["*"]}]}`
}

func scenarioRDSProxyRoleLifecycle(env *env) error {
	roleName := env.resourceName("rds-proxy-role")
	policyName := env.resourceName("rds-proxy-policy")
	defer env.cleanupAWSRole(roleName, "")

	createRoleIn := &awsiam.CreateRoleInput{
		RoleName:                 aws.String(roleName),
		AssumeRolePolicyDocument: aws.String(rdsProxyAssumeRoleDoc),
		Description:              aws.String("simulith verify"),
	}
	simCreateRole, err := env.sim.CreateRole(env.ctx, createRoleIn)
	if err != nil {
		return fmt.Errorf("simulith create role: %w", err)
	}
	if aws.ToString(simCreateRole.Role.RoleName) != roleName {
		return fmt.Errorf("simulith: create role name mismatch")
	}

	createPolicyIn := &awsiam.CreatePolicyInput{
		PolicyName:     aws.String(policyName),
		PolicyDocument: aws.String(rdsProxyPolicyDoc()),
		Description:    aws.String("simulith verify"),
	}
	simCreatePolicy, err := env.sim.CreatePolicy(env.ctx, createPolicyIn)
	if err != nil {
		return fmt.Errorf("simulith create policy: %w", err)
	}
	policyARN := aws.ToString(simCreatePolicy.Policy.Arn)
	if policyARN == "" {
		return fmt.Errorf("simulith: missing policy arn")
	}

	if _, err := env.sim.AttachRolePolicy(env.ctx, &awsiam.AttachRolePolicyInput{
		RoleName:  aws.String(roleName),
		PolicyArn: aws.String(policyARN),
	}); err != nil {
		return fmt.Errorf("simulith attach role policy: %w", err)
	}

	simGetRole, err := env.sim.GetRole(env.ctx, &awsiam.GetRoleInput{RoleName: aws.String(roleName)})
	if err != nil {
		return fmt.Errorf("simulith get role: %w", err)
	}

	simList, err := env.sim.ListAttachedRolePolicies(env.ctx, &awsiam.ListAttachedRolePoliciesInput{
		RoleName: aws.String(roleName),
	})
	if err != nil {
		return fmt.Errorf("simulith list attached role policies: %w", err)
	}
	if len(simList.AttachedPolicies) != 1 {
		return fmt.Errorf("simulith: expected one attached policy, got %d", len(simList.AttachedPolicies))
	}
	if aws.ToString(simList.AttachedPolicies[0].PolicyName) != policyName {
		return fmt.Errorf("simulith: attached policy name mismatch")
	}

	if env.skipAWS {
		if err := cleanupSimRole(env, roleName, policyARN); err != nil {
			return err
		}
		return nil
	}

	awsCreateRole, err := env.aws.CreateRole(env.ctx, createRoleIn)
	if err != nil {
		return fmt.Errorf("aws create role: %w", err)
	}
	env.registerAWSRole(roleName, "")
	if err := compareOutputs(awsCreateRole, simCreateRole); err != nil {
		return err
	}

	awsCreatePolicy, err := env.aws.CreatePolicy(env.ctx, createPolicyIn)
	if err != nil {
		return fmt.Errorf("aws create policy: %w", err)
	}
	awsPolicyARN := aws.ToString(awsCreatePolicy.Policy.Arn)
	env.awsRoles[len(env.awsRoles)-1].policyARN = awsPolicyARN

	if _, err := env.aws.AttachRolePolicy(env.ctx, &awsiam.AttachRolePolicyInput{
		RoleName:  aws.String(roleName),
		PolicyArn: aws.String(awsPolicyARN),
	}); err != nil {
		return fmt.Errorf("aws attach role policy: %w", err)
	}

	awsGetRole, err := env.aws.GetRole(env.ctx, &awsiam.GetRoleInput{RoleName: aws.String(roleName)})
	if err != nil {
		return fmt.Errorf("aws get role: %w", err)
	}
	if err := compareOutputs(awsGetRole, simGetRole); err != nil {
		return err
	}

	if err := cleanupAWSRole(env, roleName, awsPolicyARN); err != nil {
		return err
	}
	env.untrackAWSRole(roleName)
	return cleanupSimRole(env, roleName, policyARN)
}

func scenarioListRolesAfterCreate(env *env) error {
	roleName := env.resourceName("list")
	createIn := &awsiam.CreateRoleInput{
		RoleName:                 aws.String(roleName),
		AssumeRolePolicyDocument: aws.String(rdsProxyAssumeRoleDoc),
	}
	defer env.cleanupAWSRole(roleName, "")

	if _, err := env.sim.CreateRole(env.ctx, createIn); err != nil {
		return fmt.Errorf("simulith create role: %w", err)
	}

	simList, err := env.sim.ListRoles(env.ctx, &awsiam.ListRolesInput{})
	if err != nil {
		return fmt.Errorf("simulith list roles: %w", err)
	}
	if !roleInList(simList.Roles, roleName) {
		return fmt.Errorf("simulith list roles: %q not found after create", roleName)
	}

	if env.skipAWS {
		return cleanupSimRole(env, roleName, "")
	}

	if _, err := env.aws.CreateRole(env.ctx, createIn); err != nil {
		return fmt.Errorf("aws create role: %w", err)
	}
	env.registerAWSRole(roleName, "")

	awsList, err := env.aws.ListRoles(env.ctx, &awsiam.ListRolesInput{})
	if err != nil {
		return fmt.Errorf("aws list roles: %w", err)
	}
	if !roleInList(awsList.Roles, roleName) {
		return fmt.Errorf("aws list roles: %q not found after create", roleName)
	}

	return cleanupSimRole(env, roleName, "")
}

func roleInList(roles []types.Role, name string) bool {
	for _, r := range roles {
		if aws.ToString(r.RoleName) == name {
			return true
		}
	}
	return false
}

func scenarioRoleTagsLifecycle(env *env) error {
	roleName := env.resourceName("role-tags")
	defer env.cleanupAWSRole(roleName, "")

	createIn := &awsiam.CreateRoleInput{
		RoleName:                 aws.String(roleName),
		AssumeRolePolicyDocument: aws.String(rdsProxyAssumeRoleDoc),
		Description:              aws.String("simulith verify role tags"),
	}
	if _, err := env.sim.CreateRole(env.ctx, createIn); err != nil {
		return fmt.Errorf("simulith create role: %w", err)
	}

	simTags := []types.Tag{
		{Key: aws.String("Environment"), Value: aws.String("dev")},
		{Key: aws.String("simulith-verify"), Value: aws.String("role-tags")},
	}
	if _, err := env.sim.TagRole(env.ctx, &awsiam.TagRoleInput{
		RoleName: aws.String(roleName),
		Tags:     simTags,
	}); err != nil {
		return fmt.Errorf("simulith tag role: %w", err)
	}

	simList, err := env.sim.ListRoleTags(env.ctx, &awsiam.ListRoleTagsInput{RoleName: aws.String(roleName)})
	if err != nil {
		return fmt.Errorf("simulith list role tags: %w", err)
	}
	if err := assertRoleTagMap(simList, map[string]string{
		"Environment":     "dev",
		"simulith-verify": "role-tags",
	}, "simulith"); err != nil {
		return err
	}

	if _, err := env.sim.UntagRole(env.ctx, &awsiam.UntagRoleInput{
		RoleName: aws.String(roleName),
		TagKeys:  []string{"simulith-verify"},
	}); err != nil {
		return fmt.Errorf("simulith untag role: %w", err)
	}
	simAfter, err := env.sim.ListRoleTags(env.ctx, &awsiam.ListRoleTagsInput{RoleName: aws.String(roleName)})
	if err != nil {
		return fmt.Errorf("simulith list role tags after untag: %w", err)
	}
	if err := assertRoleTagMap(simAfter, map[string]string{"Environment": "dev"}, "simulith"); err != nil {
		return err
	}

	if env.skipAWS {
		if err := cleanupSimRole(env, roleName, ""); err != nil {
			return err
		}
		return nil
	}

	if _, err := env.aws.CreateRole(env.ctx, createIn); err != nil {
		return fmt.Errorf("aws create role: %w", err)
	}
	env.registerAWSRole(roleName, "")

	if _, err := env.aws.TagRole(env.ctx, &awsiam.TagRoleInput{
		RoleName: aws.String(roleName),
		Tags:     simTags,
	}); err != nil {
		return fmt.Errorf("aws tag role: %w", err)
	}

	awsList, err := env.aws.ListRoleTags(env.ctx, &awsiam.ListRoleTagsInput{RoleName: aws.String(roleName)})
	if err != nil {
		return fmt.Errorf("aws list role tags: %w", err)
	}
	if err := assertRoleTagMapsEqual(awsList, simList, "list after tag"); err != nil {
		return err
	}

	if _, err := env.aws.UntagRole(env.ctx, &awsiam.UntagRoleInput{
		RoleName: aws.String(roleName),
		TagKeys:  []string{"simulith-verify"},
	}); err != nil {
		return fmt.Errorf("aws untag role: %w", err)
	}
	awsAfter, err := env.aws.ListRoleTags(env.ctx, &awsiam.ListRoleTagsInput{RoleName: aws.String(roleName)})
	if err != nil {
		return fmt.Errorf("aws list role tags after untag: %w", err)
	}
	if err := assertRoleTagMapsEqual(awsAfter, simAfter, "list after untag"); err != nil {
		return err
	}

	if err := cleanupAWSRole(env, roleName, ""); err != nil {
		return err
	}
	env.untrackAWSRole(roleName)

	if err := cleanupSimRole(env, roleName, ""); err != nil {
		return err
	}
	return nil
}

func scenarioPolicyTagsLifecycle(env *env) error {
	policyName := env.resourceName("policy-tags")
	defer env.cleanupAWSPolicy(policyName)

	createIn := &awsiam.CreatePolicyInput{
		PolicyName:     aws.String(policyName),
		PolicyDocument: aws.String(rdsProxyPolicyDoc()),
		Description:    aws.String("simulith verify policy tags"),
	}
	simCreate, err := env.sim.CreatePolicy(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("simulith create policy: %w", err)
	}
	policyARN := aws.ToString(simCreate.Policy.Arn)
	if policyARN == "" {
		return fmt.Errorf("simulith: missing policy arn")
	}

	simTags := []types.Tag{
		{Key: aws.String("Environment"), Value: aws.String("dev")},
		{Key: aws.String("simulith-verify"), Value: aws.String("policy-tags")},
	}
	if _, err := env.sim.TagPolicy(env.ctx, &awsiam.TagPolicyInput{
		PolicyArn: aws.String(policyARN),
		Tags:      simTags,
	}); err != nil {
		return fmt.Errorf("simulith tag policy: %w", err)
	}

	simList, err := env.sim.ListPolicyTags(env.ctx, &awsiam.ListPolicyTagsInput{PolicyArn: aws.String(policyARN)})
	if err != nil {
		return fmt.Errorf("simulith list policy tags: %w", err)
	}
	if err := assertPolicyTagMap(simList, map[string]string{
		"Environment":     "dev",
		"simulith-verify": "policy-tags",
	}, "simulith"); err != nil {
		return err
	}

	if _, err := env.sim.UntagPolicy(env.ctx, &awsiam.UntagPolicyInput{
		PolicyArn: aws.String(policyARN),
		TagKeys:   []string{"simulith-verify"},
	}); err != nil {
		return fmt.Errorf("simulith untag policy: %w", err)
	}
	simAfter, err := env.sim.ListPolicyTags(env.ctx, &awsiam.ListPolicyTagsInput{PolicyArn: aws.String(policyARN)})
	if err != nil {
		return fmt.Errorf("simulith list policy tags after untag: %w", err)
	}
	if err := assertPolicyTagMap(simAfter, map[string]string{"Environment": "dev"}, "simulith"); err != nil {
		return err
	}

	if env.skipAWS {
		if _, err := env.sim.DeletePolicy(env.ctx, &awsiam.DeletePolicyInput{PolicyArn: aws.String(policyARN)}); err != nil {
			return fmt.Errorf("simulith delete policy: %w", err)
		}
		return nil
	}

	awsCreate, err := env.aws.CreatePolicy(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("aws create policy: %w", err)
	}
	awsPolicyARN := aws.ToString(awsCreate.Policy.Arn)
	env.registerAWSPolicy(policyName, awsPolicyARN)

	if _, err := env.aws.TagPolicy(env.ctx, &awsiam.TagPolicyInput{
		PolicyArn: aws.String(awsPolicyARN),
		Tags:      simTags,
	}); err != nil {
		return fmt.Errorf("aws tag policy: %w", err)
	}

	awsList, err := env.aws.ListPolicyTags(env.ctx, &awsiam.ListPolicyTagsInput{PolicyArn: aws.String(awsPolicyARN)})
	if err != nil {
		return fmt.Errorf("aws list policy tags: %w", err)
	}
	if err := assertPolicyTagMapsEqual(awsList, simList, "list after tag"); err != nil {
		return err
	}

	if _, err := env.aws.UntagPolicy(env.ctx, &awsiam.UntagPolicyInput{
		PolicyArn: aws.String(awsPolicyARN),
		TagKeys:   []string{"simulith-verify"},
	}); err != nil {
		return fmt.Errorf("aws untag policy: %w", err)
	}
	awsAfter, err := env.aws.ListPolicyTags(env.ctx, &awsiam.ListPolicyTagsInput{PolicyArn: aws.String(awsPolicyARN)})
	if err != nil {
		return fmt.Errorf("aws list policy tags after untag: %w", err)
	}
	if err := assertPolicyTagMapsEqual(awsAfter, simAfter, "list after untag"); err != nil {
		return err
	}

	if err := cleanupAWSPolicy(env, awsPolicyARN); err != nil {
		return err
	}
	env.untrackAWSPolicy(policyName)

	if _, err := env.sim.DeletePolicy(env.ctx, &awsiam.DeletePolicyInput{PolicyArn: aws.String(policyARN)}); err != nil {
		return fmt.Errorf("simulith delete policy: %w", err)
	}
	return nil
}

func roleTagsToMap(out *awsiam.ListRoleTagsOutput) map[string]string {
	m := make(map[string]string, len(out.Tags))
	for _, t := range out.Tags {
		k := strings.TrimSpace(aws.ToString(t.Key))
		if k == "" {
			continue
		}
		m[k] = aws.ToString(t.Value)
	}
	return m
}

func assertRoleTagMap(out *awsiam.ListRoleTagsOutput, want map[string]string, side string) error {
	got := roleTagsToMap(out)
	for k, v := range want {
		if got[k] != v {
			return fmt.Errorf("%s list role tags: key %q want %q got %q", side, k, v, got[k])
		}
	}
	if len(got) != len(want) {
		return fmt.Errorf("%s list role tags: want %d tags got %d (%v)", side, len(want), len(got), got)
	}
	return nil
}

func assertRoleTagMapsEqual(awsOut, simOut *awsiam.ListRoleTagsOutput, step string) error {
	a := roleTagsToMap(awsOut)
	b := roleTagsToMap(simOut)
	if len(a) != len(b) {
		return fmt.Errorf("%s: tag count mismatch aws=%v sim=%v", step, a, b)
	}
	for k, av := range a {
		if bv := b[k]; bv != av {
			return fmt.Errorf("%s: key %q aws=%q sim=%q", step, k, av, bv)
		}
	}
	return nil
}

func policyTagsToMap(out *awsiam.ListPolicyTagsOutput) map[string]string {
	m := make(map[string]string, len(out.Tags))
	for _, t := range out.Tags {
		k := strings.TrimSpace(aws.ToString(t.Key))
		if k == "" {
			continue
		}
		m[k] = aws.ToString(t.Value)
	}
	return m
}

func assertPolicyTagMap(out *awsiam.ListPolicyTagsOutput, want map[string]string, side string) error {
	got := policyTagsToMap(out)
	for k, v := range want {
		if got[k] != v {
			return fmt.Errorf("%s list policy tags: key %q want %q got %q", side, k, v, got[k])
		}
	}
	if len(got) != len(want) {
		return fmt.Errorf("%s list policy tags: want %d tags got %d (%v)", side, len(want), len(got), got)
	}
	return nil
}

func assertPolicyTagMapsEqual(awsOut, simOut *awsiam.ListPolicyTagsOutput, step string) error {
	a := policyTagsToMap(awsOut)
	b := policyTagsToMap(simOut)
	if len(a) != len(b) {
		return fmt.Errorf("%s: tag count mismatch aws=%v sim=%v", step, a, b)
	}
	for k, av := range a {
		if bv := b[k]; bv != av {
			return fmt.Errorf("%s: tag %q aws=%q sim=%q", step, k, av, bv)
		}
	}
	return nil
}

func scenarioManagedPolicyGet(env *env) error {
	policyName := env.resourceName("managed-policy")
	defer env.cleanupAWSPolicy(policyName)

	createIn := &awsiam.CreatePolicyInput{
		PolicyName:     aws.String(policyName),
		PolicyDocument: aws.String(rdsProxyPolicyDoc()),
		Description:    aws.String("simulith verify get policy"),
	}
	simCreate, err := env.sim.CreatePolicy(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("simulith create policy: %w", err)
	}
	policyARN := aws.ToString(simCreate.Policy.Arn)
	if policyARN == "" {
		return fmt.Errorf("simulith: missing policy arn")
	}

	simGet, err := env.sim.GetPolicy(env.ctx, &awsiam.GetPolicyInput{PolicyArn: aws.String(policyARN)})
	if err != nil {
		return fmt.Errorf("simulith get policy: %w", err)
	}

	if env.skipAWS {
		if _, err := env.sim.DeletePolicy(env.ctx, &awsiam.DeletePolicyInput{PolicyArn: aws.String(policyARN)}); err != nil {
			return fmt.Errorf("simulith delete policy: %w", err)
		}
		return nil
	}

	awsCreate, err := env.aws.CreatePolicy(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("aws create policy: %w", err)
	}
	awsPolicyARN := aws.ToString(awsCreate.Policy.Arn)
	env.registerAWSPolicy(policyName, awsPolicyARN)

	awsGet, err := env.aws.GetPolicy(env.ctx, &awsiam.GetPolicyInput{PolicyArn: aws.String(awsPolicyARN)})
	if err != nil {
		return fmt.Errorf("aws get policy: %w", err)
	}
	if err := compareOutputs(awsGet, simGet); err != nil {
		return err
	}

	if err := cleanupAWSPolicy(env, awsPolicyARN); err != nil {
		return err
	}
	env.untrackAWSPolicy(policyName)

	if _, err := env.sim.DeletePolicy(env.ctx, &awsiam.DeletePolicyInput{PolicyArn: aws.String(policyARN)}); err != nil {
		return fmt.Errorf("simulith delete policy: %w", err)
	}
	return nil
}

func scenarioRoleInlinePolicy(env *env) error {
	roleName := env.resourceName("inline-role")
	policyName := env.resourceName("inline-policy")
	defer env.cleanupAWSRole(roleName, "")

	createRoleIn := &awsiam.CreateRoleInput{
		RoleName:                 aws.String(roleName),
		AssumeRolePolicyDocument: aws.String(rdsProxyAssumeRoleDoc),
		Description:              aws.String("simulith verify inline policy"),
	}
	putIn := &awsiam.PutRolePolicyInput{
		RoleName:       aws.String(roleName),
		PolicyName:     aws.String(policyName),
		PolicyDocument: aws.String(rdsProxyPolicyDoc()),
	}
	getIn := &awsiam.GetRolePolicyInput{
		RoleName:   aws.String(roleName),
		PolicyName: aws.String(policyName),
	}
	deleteIn := &awsiam.DeleteRolePolicyInput{
		RoleName:   aws.String(roleName),
		PolicyName: aws.String(policyName),
	}

	if _, err := env.sim.CreateRole(env.ctx, createRoleIn); err != nil {
		return fmt.Errorf("simulith create role: %w", err)
	}
	if _, err := env.sim.PutRolePolicy(env.ctx, putIn); err != nil {
		return fmt.Errorf("simulith put role policy: %w", err)
	}
	simGet, err := env.sim.GetRolePolicy(env.ctx, getIn)
	if err != nil {
		return fmt.Errorf("simulith get role policy: %w", err)
	}
	if aws.ToString(simGet.PolicyName) != policyName {
		return fmt.Errorf("simulith: inline policy name mismatch")
	}
	if _, err := env.sim.DeleteRolePolicy(env.ctx, deleteIn); err != nil {
		return fmt.Errorf("simulith delete role policy: %w", err)
	}
	if err := assertInlinePolicyGone(env, env.sim, getIn, "simulith"); err != nil {
		return err
	}
	if _, err := env.sim.DeleteRole(env.ctx, &awsiam.DeleteRoleInput{RoleName: aws.String(roleName)}); err != nil {
		return fmt.Errorf("simulith delete role: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	if _, err := env.aws.CreateRole(env.ctx, createRoleIn); err != nil {
		return fmt.Errorf("aws create role: %w", err)
	}
	env.registerAWSRole(roleName, "")

	if _, err := env.aws.PutRolePolicy(env.ctx, putIn); err != nil {
		return fmt.Errorf("aws put role policy: %w", err)
	}
	awsGet, err := env.aws.GetRolePolicy(env.ctx, getIn)
	if err != nil {
		return fmt.Errorf("aws get role policy: %w", err)
	}
	if err := compareOutputs(awsGet, simGet); err != nil {
		return err
	}

	if _, err := env.aws.DeleteRolePolicy(env.ctx, deleteIn); err != nil {
		return fmt.Errorf("aws delete role policy: %w", err)
	}
	if err := assertInlinePolicyGone(env, env.aws, getIn, "aws"); err != nil {
		return err
	}

	if err := cleanupAWSRole(env, roleName, ""); err != nil {
		return err
	}
	env.untrackAWSRole(roleName)
	return nil
}

func assertInlinePolicyGone(env *env, client *awsiam.Client, in *awsiam.GetRolePolicyInput, side string) error {
	_, err := client.GetRolePolicy(env.ctx, in)
	if err == nil {
		return fmt.Errorf("%s: expected inline policy not found after delete", side)
	}
	var notFound *types.NoSuchEntityException
	if !errors.As(err, &notFound) {
		return fmt.Errorf("%s get role policy after delete: %w", side, err)
	}
	return nil
}

func cleanupSimRole(env *env, roleName, policyARN string) error {
	if policyARN != "" {
		if _, err := env.sim.DetachRolePolicy(env.ctx, &awsiam.DetachRolePolicyInput{
			RoleName:  aws.String(roleName),
			PolicyArn: aws.String(policyARN),
		}); err != nil {
			return fmt.Errorf("simulith detach role policy: %w", err)
		}
		if _, err := env.sim.DeletePolicy(env.ctx, &awsiam.DeletePolicyInput{PolicyArn: aws.String(policyARN)}); err != nil {
			return fmt.Errorf("simulith delete policy: %w", err)
		}
	}
	if _, err := env.sim.DeleteRole(env.ctx, &awsiam.DeleteRoleInput{RoleName: aws.String(roleName)}); err != nil {
		return fmt.Errorf("simulith delete role: %w", err)
	}
	return nil
}

func cleanupAWSRole(env *env, roleName, policyARN string) error {
	if env.skipAWS || env.aws == nil {
		return nil
	}
	if err := deleteInlineRolePolicies(env, roleName); err != nil {
		return err
	}
	if policyARN != "" {
		if _, err := env.aws.DetachRolePolicy(env.ctx, &awsiam.DetachRolePolicyInput{
			RoleName:  aws.String(roleName),
			PolicyArn: aws.String(policyARN),
		}); err != nil {
			var notFound *types.NoSuchEntityException
			if !errors.As(err, &notFound) {
				return fmt.Errorf("aws detach role policy: %w", err)
			}
		}
		if _, err := env.aws.DeletePolicy(env.ctx, &awsiam.DeletePolicyInput{PolicyArn: aws.String(policyARN)}); err != nil {
			var notFound *types.NoSuchEntityException
			if !errors.As(err, &notFound) {
				return fmt.Errorf("aws delete policy: %w", err)
			}
		}
	}
	if _, err := env.aws.DeleteRole(env.ctx, &awsiam.DeleteRoleInput{RoleName: aws.String(roleName)}); err != nil {
		var notFound *types.NoSuchEntityException
		if !errors.As(err, &notFound) {
			return fmt.Errorf("aws delete role: %w", err)
		}
	}
	return nil
}

// deleteInlineRolePolicies removes inline policies so DeleteRole is not rejected.
func deleteInlineRolePolicies(env *env, roleName string) error {
	var marker *string
	for {
		out, err := env.aws.ListRolePolicies(env.ctx, &awsiam.ListRolePoliciesInput{
			RoleName: aws.String(roleName),
			Marker:   marker,
		})
		if err != nil {
			var notFound *types.NoSuchEntityException
			if errors.As(err, &notFound) {
				return nil
			}
			return fmt.Errorf("aws list role policies: %w", err)
		}
		for _, name := range out.PolicyNames {
			_, err := env.aws.DeleteRolePolicy(env.ctx, &awsiam.DeleteRolePolicyInput{
				RoleName:   aws.String(roleName),
				PolicyName: aws.String(name),
			})
			if err != nil {
				var notFound *types.NoSuchEntityException
				if !errors.As(err, &notFound) {
					return fmt.Errorf("aws delete role policy %q: %w", name, err)
				}
			}
		}
		if !out.IsTruncated {
			return nil
		}
		marker = out.Marker
	}
}

func (env *env) cleanupAWSRole(roleName, policyARN string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil || roleName == "" {
		return
	}
	if policyARN == "" {
		for _, item := range env.awsRoles {
			if item.roleName == roleName {
				policyARN = item.policyARN
				break
			}
		}
	}
	if err := cleanupAWSRole(env, roleName, policyARN); err != nil {
		fmt.Fprintf(env.output, "  warn: could not delete AWS role %q: %v\n", roleName, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, roleName)
		}
		return
	}
	env.untrackAWSRole(roleName)
}

func (env *env) registerAWSPolicy(name, arn string) {
	if env.skipAWS || env.skipAWSCleanup || name == "" {
		return
	}
	env.awsPolicies = append(env.awsPolicies, awsPolicyCleanup{name: name, arn: arn})
}

func (env *env) untrackAWSPolicy(name string) {
	out := env.awsPolicies[:0]
	for _, existing := range env.awsPolicies {
		if existing.name != name {
			out = append(out, existing)
		}
	}
	env.awsPolicies = out
}

func (env *env) cleanupAWSPolicy(nameOrARN string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil || nameOrARN == "" {
		return
	}
	arn := nameOrARN
	if !strings.HasPrefix(arn, "arn:") {
		for _, item := range env.awsPolicies {
			if item.name == nameOrARN {
				arn = item.arn
				break
			}
		}
	}
	if arn == "" || !strings.HasPrefix(arn, "arn:") {
		return
	}
	if err := cleanupAWSPolicy(env, arn); err != nil {
		fmt.Fprintf(env.output, "  warn: could not delete AWS policy %q: %v\n", arn, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, arn)
		}
		return
	}
	for _, item := range env.awsPolicies {
		if item.arn == arn {
			env.untrackAWSPolicy(item.name)
			break
		}
	}
}

func cleanupAWSPolicy(env *env, policyARN string) error {
	if _, err := env.aws.DeletePolicy(env.ctx, &awsiam.DeletePolicyInput{PolicyArn: aws.String(policyARN)}); err != nil {
		var notFound *types.NoSuchEntityException
		if errors.As(err, &notFound) {
			return nil
		}
		return err
	}
	return nil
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
	ok, diff, detail := compare.EqualIAMWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
