package cloudformation

import (
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscfn "github.com/aws/aws-sdk-go-v2/service/cloudformation"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "stack-lifecycle", run: scenarioStackLifecycle},
	{name: "validate-template", run: scenarioValidateTemplate},
	{name: "nested-stack", run: scenarioNestedStack},
	{name: "ec2-launch-template-asg-stack", run: scenarioEC2LaunchTemplateASGStack},
}

func emptyStackTemplate() string {
	return `{"AWSTemplateFormatVersion":"2010-09-09","Resources":{}}`
}

func iamRoleTemplate(roleName string) string {
	return fmt.Sprintf(`{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "VerifyRole": {
      "Type": "AWS::IAM::Role",
      "Properties": {
        "RoleName": %q,
        "AssumeRolePolicyDocument": "{\"Version\":\"2012-10-17\",\"Statement\":[{\"Effect\":\"Allow\",\"Principal\":{\"Service\":\"lambda.amazonaws.com\"},\"Action\":\"sts:AssumeRole\"}]}"
      }
    }
  }
}`, roleName)
}

func scenarioStackLifecycle(env *env) error {
	stackName := env.stackName("lifecycle")
	defer env.cleanupAWSStack(stackName)

	createIn := &awscfn.CreateStackInput{
		StackName:    aws.String(stackName),
		TemplateBody: aws.String(emptyStackTemplate()),
	}
	if _, err := env.sim.CreateStack(env.ctx, createIn); err != nil {
		return fmt.Errorf("simulith create stack: %w", err)
	}

	simDesc, err := describeStackWhenReady(env, env.sim, stackName, types.StackStatusCreateComplete)
	if err != nil {
		return fmt.Errorf("simulith wait create: %w", err)
	}
	if aws.ToString(simDesc.Stacks[0].StackName) != stackName {
		return fmt.Errorf("simulith: stack name mismatch")
	}
	if err := assertStackInspectionOps(env, env.sim, stackName); err != nil {
		return fmt.Errorf("simulith stack inspection: %w", err)
	}

	updateIn := &awscfn.UpdateStackInput{
		StackName:    aws.String(stackName),
		TemplateBody: aws.String(emptyStackTemplate()),
	}
	if _, err := env.sim.UpdateStack(env.ctx, updateIn); err != nil {
		return fmt.Errorf("simulith update stack: %w", err)
	}
	if _, err := describeStackWhenReady(env, env.sim, stackName, types.StackStatusUpdateComplete); err != nil {
		return fmt.Errorf("simulith wait update: %w", err)
	}

	if env.skipAWS {
		if _, err := env.sim.DeleteStack(env.ctx, &awscfn.DeleteStackInput{StackName: aws.String(stackName)}); err != nil {
			return fmt.Errorf("simulith delete stack: %w", err)
		}
		if err := waitStackDeleted(env, env.sim, stackName); err != nil {
			return fmt.Errorf("simulith wait delete: %w", err)
		}
		return nil
	}

	if _, err := env.aws.CreateStack(env.ctx, createIn); err != nil {
		return fmt.Errorf("aws create stack: %w", err)
	}
	env.registerAWSStack(stackName)

	awsDesc, err := describeStackWhenReady(env, env.aws, stackName, types.StackStatusCreateComplete)
	if err != nil {
		return fmt.Errorf("aws wait create: %w", err)
	}
	if err := compareOutputs(awsDesc, simDesc); err != nil {
		return err
	}
	if err := compareStackInspectionOps(env, stackName); err != nil {
		return err
	}

	if _, err := env.aws.UpdateStack(env.ctx, updateIn); err != nil {
		return fmt.Errorf("aws update stack: %w", err)
	}
	if _, err := describeStackWhenReady(env, env.aws, stackName, types.StackStatusUpdateComplete); err != nil {
		return fmt.Errorf("aws wait update: %w", err)
	}

	if _, err := env.aws.DeleteStack(env.ctx, &awscfn.DeleteStackInput{StackName: aws.String(stackName)}); err != nil {
		return fmt.Errorf("aws delete stack: %w", err)
	}
	env.unregisterAWSStack(stackName)
	return nil
}

func scenarioNestedStack(env *env) error {
	stackName := env.stackName("nested-parent")
	defer env.cleanupAWSStack(stackName)

	roleName := env.resourceName("nested-role")
	childTemplate := fmt.Sprintf(`{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "NestedRole": {
      "Type": "AWS::IAM::Role",
      "Properties": {
        "RoleName": %q,
        "AssumeRolePolicyDocument": "{\"Version\":\"2012-10-17\",\"Statement\":[{\"Effect\":\"Allow\",\"Principal\":{\"Service\":\"lambda.amazonaws.com\"},\"Action\":\"sts:AssumeRole\"}]}"
      }
    }
  }
}`, roleName)
	parentTemplate := fmt.Sprintf(`{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "Child": {
      "Type": "AWS::CloudFormation::Stack",
      "Properties": {
        "TemplateBody": %q
      }
    }
  }
}`, childTemplate)

	caps := []types.Capability{types.CapabilityCapabilityNamedIam}
	if _, err := env.sim.CreateStack(env.ctx, &awscfn.CreateStackInput{
		StackName:    aws.String(stackName),
		TemplateBody: aws.String(parentTemplate),
		Capabilities: caps,
	}); err != nil {
		return fmt.Errorf("simulith create nested parent: %w", err)
	}
	if _, err := describeStackWhenReady(env, env.sim, stackName, types.StackStatusCreateComplete); err != nil {
		return fmt.Errorf("simulith wait nested parent: %w", err)
	}
	childName := stackName + "-Child"
	childDesc, err := describeStackWhenReady(env, env.sim, childName, types.StackStatusCreateComplete)
	if err != nil {
		return fmt.Errorf("simulith wait nested child: %w", err)
	}
	if len(childDesc.Stacks) == 0 {
		return fmt.Errorf("nested child stack %q missing", childName)
	}
	res, err := env.sim.DescribeStackResources(env.ctx, &awscfn.DescribeStackResourcesInput{
		StackName: aws.String(stackName),
	})
	if err != nil {
		return fmt.Errorf("DescribeStackResources parent: %w", err)
	}
	found := false
	for _, r := range res.StackResources {
		if aws.ToString(r.ResourceType) == "AWS::CloudFormation::Stack" && aws.ToString(r.LogicalResourceId) == "Child" {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("parent stack missing AWS::CloudFormation::Stack resource")
	}
	if _, err := env.sim.DeleteStack(env.ctx, &awscfn.DeleteStackInput{StackName: aws.String(stackName)}); err != nil {
		return fmt.Errorf("simulith delete nested parent: %w", err)
	}
	if err := waitStackDeleted(env, env.sim, stackName); err != nil {
		return fmt.Errorf("simulith wait delete parent: %w", err)
	}
	if err := waitStackDeleted(env, env.sim, childName); err != nil {
		return fmt.Errorf("simulith wait delete child: %w", err)
	}
	return nil
}

func scenarioValidateTemplate(env *env) error {
	roleName := env.resourceName("validate-role")
	template := iamRoleTemplate(roleName)

	simOut, err := env.sim.ValidateTemplate(env.ctx, &awscfn.ValidateTemplateInput{
		TemplateBody: aws.String(template),
	})
	if err != nil {
		return fmt.Errorf("simulith validate template: %w", err)
	}
	if !hasCapability(simOut.Capabilities, types.CapabilityCapabilityNamedIam) {
		return fmt.Errorf("simulith: expected CAPABILITY_NAMED_IAM")
	}

	if env.skipAWS {
		return nil
	}

	awsOut, err := env.aws.ValidateTemplate(env.ctx, &awscfn.ValidateTemplateInput{
		TemplateBody: aws.String(template),
	})
	if err != nil {
		return fmt.Errorf("aws validate template: %w", err)
	}
	return compareOutputs(awsOut, simOut)
}

func assertStackInspectionOps(env *env, client *awscfn.Client, stackName string) error {
	if _, err := client.DescribeStackEvents(env.ctx, &awscfn.DescribeStackEventsInput{
		StackName: aws.String(stackName),
	}); err != nil {
		return fmt.Errorf("DescribeStackEvents: %w", err)
	}
	if _, err := client.DescribeStackResources(env.ctx, &awscfn.DescribeStackResourcesInput{
		StackName: aws.String(stackName),
	}); err != nil {
		return fmt.Errorf("DescribeStackResources: %w", err)
	}
	if _, err := client.ListStackResources(env.ctx, &awscfn.ListStackResourcesInput{
		StackName: aws.String(stackName),
	}); err != nil {
		return fmt.Errorf("ListStackResources: %w", err)
	}
	return nil
}

func compareStackInspectionOps(env *env, stackName string) error {
	simEvents, err := env.sim.DescribeStackEvents(env.ctx, &awscfn.DescribeStackEventsInput{
		StackName: aws.String(stackName),
	})
	if err != nil {
		return fmt.Errorf("simulith DescribeStackEvents: %w", err)
	}
	awsEvents, err := env.aws.DescribeStackEvents(env.ctx, &awscfn.DescribeStackEventsInput{
		StackName: aws.String(stackName),
	})
	if err != nil {
		return fmt.Errorf("aws DescribeStackEvents: %w", err)
	}
	if err := compareOutputs(awsEvents, simEvents); err != nil {
		return fmt.Errorf("DescribeStackEvents: %w", err)
	}

	simRes, err := env.sim.DescribeStackResources(env.ctx, &awscfn.DescribeStackResourcesInput{
		StackName: aws.String(stackName),
	})
	if err != nil {
		return fmt.Errorf("simulith DescribeStackResources: %w", err)
	}
	awsRes, err := env.aws.DescribeStackResources(env.ctx, &awscfn.DescribeStackResourcesInput{
		StackName: aws.String(stackName),
	})
	if err != nil {
		return fmt.Errorf("aws DescribeStackResources: %w", err)
	}
	if err := compareOutputs(awsRes, simRes); err != nil {
		return fmt.Errorf("DescribeStackResources: %w", err)
	}

	simList, err := env.sim.ListStackResources(env.ctx, &awscfn.ListStackResourcesInput{
		StackName: aws.String(stackName),
	})
	if err != nil {
		return fmt.Errorf("simulith ListStackResources: %w", err)
	}
	awsList, err := env.aws.ListStackResources(env.ctx, &awscfn.ListStackResourcesInput{
		StackName: aws.String(stackName),
	})
	if err != nil {
		return fmt.Errorf("aws ListStackResources: %w", err)
	}
	if err := compareOutputs(awsList, simList); err != nil {
		return fmt.Errorf("ListStackResources: %w", err)
	}
	return nil
}

func hasCapability(caps []types.Capability, want types.Capability) bool {
	for _, c := range caps {
		if c == want {
			return true
		}
	}
	return false
}

func describeStackWhenReady(env *env, client *awscfn.Client, stackName string, want types.StackStatus) (*awscfn.DescribeStacksOutput, error) {
	for i := 0; i < 30; i++ {
		out, err := client.DescribeStacks(env.ctx, &awscfn.DescribeStacksInput{
			StackName: aws.String(stackName),
		})
		if err != nil {
			return nil, err
		}
		if len(out.Stacks) == 0 {
			return nil, fmt.Errorf("stack %q not found", stackName)
		}
		st := out.Stacks[0]
		status := st.StackStatus
		if status == want {
			return out, nil
		}
		if status == types.StackStatusRollbackComplete || status == types.StackStatusUpdateRollbackComplete {
			reason := aws.ToString(st.StackStatusReason)
			return nil, fmt.Errorf("stack %q failed: %s (%s)", stackName, status, reason)
		}
		env.sleep()
	}
	return nil, fmt.Errorf("timeout waiting for stack %q status %s", stackName, want)
}

func waitStackDeleted(env *env, client *awscfn.Client, stackName string) error {
	for i := 0; i < 30; i++ {
		_, err := client.DescribeStacks(env.ctx, &awscfn.DescribeStacksInput{
			StackName: aws.String(stackName),
		})
		if err != nil && stackNotFound(err) {
			return nil
		}
		if err == nil {
			env.sleep()
			continue
		}
		return err
	}
	return fmt.Errorf("timeout waiting for stack %q delete", stackName)
}

func stackNotFound(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "does not exist") || strings.Contains(msg, "not found")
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
	ok, diff, detail := compare.EqualCloudFormationWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
