package cloudformation

import (
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscfn "github.com/aws/aws-sdk-go-v2/service/cloudformation"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
)

func ec2LaunchTemplateASGTemplate(ltName, asgName string) string {
	return fmt.Sprintf(`{
  "AWSTemplateFormatVersion": "2010-09-09",
  "Resources": {
    "AppLaunchTemplate": {
      "Type": "AWS::EC2::LaunchTemplate",
      "Properties": {
        "LaunchTemplateName": %q,
        "LaunchTemplateData": {
          "ImageId": "ami-0123456789abcdef0",
          "InstanceType": "t3.micro"
        }
      }
    },
    "AppASG": {
      "Type": "AWS::AutoScaling::AutoScalingGroup",
      "DependsOn": "AppLaunchTemplate",
      "Properties": {
        "AutoScalingGroupName": %q,
        "LaunchTemplate": {
          "LaunchTemplateName": { "Ref": "AppLaunchTemplate" },
          "Version": "$Default"
        },
        "MinSize": "0",
        "MaxSize": "1",
        "DesiredCapacity": "0"
      }
    }
  }
}`, ltName, asgName)
}

func scenarioEC2LaunchTemplateASGStack(env *env) error {
	stackName := env.stackName("ec2-asg")
	ltName := env.resourceName("cfn-lt")
	asgName := env.resourceName("cfn-asg")
	template := ec2LaunchTemplateASGTemplate(ltName, asgName)

	if _, err := env.sim.CreateStack(env.ctx, &awscfn.CreateStackInput{
		StackName:    aws.String(stackName),
		TemplateBody: aws.String(template),
	}); err != nil {
		return fmt.Errorf("simulith create stack: %w", err)
	}
	defer env.cleanupAWSStack(stackName)

	if _, err := describeStackWhenReady(env, env.sim, stackName, types.StackStatusCreateComplete); err != nil {
		return fmt.Errorf("simulith wait create: %w", err)
	}

	res, err := env.sim.DescribeStackResources(env.ctx, &awscfn.DescribeStackResourcesInput{
		StackName: aws.String(stackName),
	})
	if err != nil {
		return fmt.Errorf("DescribeStackResources: %w", err)
	}
	var foundLT, foundASG bool
	for _, r := range res.StackResources {
		switch aws.ToString(r.ResourceType) {
		case "AWS::EC2::LaunchTemplate":
			if aws.ToString(r.LogicalResourceId) == "AppLaunchTemplate" {
				foundLT = true
			}
		case "AWS::AutoScaling::AutoScalingGroup":
			if aws.ToString(r.LogicalResourceId) == "AppASG" {
				foundASG = true
			}
		}
	}
	if !foundLT || !foundASG {
		return fmt.Errorf("stack resources missing LT=%v ASG=%v", foundLT, foundASG)
	}

	if _, err := env.sim.DeleteStack(env.ctx, &awscfn.DeleteStackInput{StackName: aws.String(stackName)}); err != nil {
		return fmt.Errorf("simulith delete stack: %w", err)
	}
	if err := waitStackDeleted(env, env.sim, stackName); err != nil {
		return fmt.Errorf("simulith wait delete: %w", err)
	}
	return nil
}