package ec2

import (
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsec2 "github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

const verifyOpenSSHPub = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWiVhczylmTWs simulith-verify"

func scenarioEC2KeyPairLifecycle(env *env) error {
	name := env.resourceName("key")
	_, err := env.sim.ImportKeyPair(env.ctx, &awsec2.ImportKeyPairInput{
		KeyName:           aws.String(name),
		PublicKeyMaterial: []byte(verifyOpenSSHPub),
	})
	if err != nil {
		return fmt.Errorf("import key pair: %w", err)
	}
	defer func() {
		_, _ = env.sim.DeleteKeyPair(env.ctx, &awsec2.DeleteKeyPairInput{KeyName: aws.String(name)})
	}()

	desc, err := env.sim.DescribeKeyPairs(env.ctx, &awsec2.DescribeKeyPairsInput{
		KeyNames: []string{name},
	})
	if err != nil {
		return fmt.Errorf("describe key pairs: %w", err)
	}
	if len(desc.KeyPairs) != 1 {
		return fmt.Errorf("describe key pairs: want 1, got %d", len(desc.KeyPairs))
	}
	if aws.ToString(desc.KeyPairs[0].KeyName) != name {
		return fmt.Errorf("key name %q want %q", aws.ToString(desc.KeyPairs[0].KeyName), name)
	}
	return nil
}

func scenarioEC2DescribeImages(env *env) error {
	byID, err := env.sim.DescribeImages(env.ctx, &awsec2.DescribeImagesInput{
		ImageIds: []string{"ami-0c02fb55956c7d316"},
	})
	if err != nil {
		return fmt.Errorf("describe image by id: %w", err)
	}
	if len(byID.Images) != 1 {
		return fmt.Errorf("describe image by id: want 1, got %d", len(byID.Images))
	}
	if aws.ToString(byID.Images[0].ImageId) != "ami-0c02fb55956c7d316" {
		return fmt.Errorf("image id %q", aws.ToString(byID.Images[0].ImageId))
	}

	filtered, err := env.sim.DescribeImages(env.ctx, &awsec2.DescribeImagesInput{
		Owners: []string{"amazon"},
		Filters: []types.Filter{{
			Name:   aws.String("architecture"),
			Values: []string{"x86_64"},
		}},
	})
	if err != nil {
		return fmt.Errorf("describe images owners+filter: %w", err)
	}
	foundSimAMI := false
	for _, img := range filtered.Images {
		if aws.ToString(img.ImageId) == simOnlyAMI {
			foundSimAMI = true
			break
		}
	}
	if !foundSimAMI {
		return fmt.Errorf("describe images: catalog missing %s", simOnlyAMI)
	}

	synth, err := env.sim.DescribeImages(env.ctx, &awsec2.DescribeImagesInput{
		ImageIds: []string{"ami-verifycatalog001"},
	})
	if err != nil {
		return fmt.Errorf("describe synthetic image: %w", err)
	}
	if len(synth.Images) != 1 || aws.ToString(synth.Images[0].ImageId) != "ami-verifycatalog001" {
		return fmt.Errorf("synthetic ami missing")
	}
	return nil
}

func scenarioEC2LaunchTemplateLifecycle(env *env) error {
	ltName := env.resourceName("lt-catalog")
	createOut, err := env.sim.CreateLaunchTemplate(env.ctx, &awsec2.CreateLaunchTemplateInput{
		LaunchTemplateName: aws.String(ltName),
		LaunchTemplateData: &types.RequestLaunchTemplateData{
			ImageId:      aws.String(simOnlyAMI),
			InstanceType: types.InstanceType(verifyInstanceType),
		},
	})
	if err != nil {
		return fmt.Errorf("create launch template: %w", err)
	}
	defer func() {
		_, _ = env.sim.DeleteLaunchTemplate(env.ctx, &awsec2.DeleteLaunchTemplateInput{
			LaunchTemplateName: aws.String(ltName),
		})
	}()

	if createOut.LaunchTemplate == nil || aws.ToString(createOut.LaunchTemplate.LaunchTemplateName) != ltName {
		return fmt.Errorf("create launch template: unexpected response")
	}

	desc, err := env.sim.DescribeLaunchTemplates(env.ctx, &awsec2.DescribeLaunchTemplatesInput{
		LaunchTemplateNames: []string{ltName},
	})
	if err != nil {
		return fmt.Errorf("describe launch templates: %w", err)
	}
	if len(desc.LaunchTemplates) != 1 {
		return fmt.Errorf("describe launch templates: want 1, got %d", len(desc.LaunchTemplates))
	}
	if aws.ToString(desc.LaunchTemplates[0].LaunchTemplateName) != ltName {
		return fmt.Errorf("launch template name %q", aws.ToString(desc.LaunchTemplates[0].LaunchTemplateName))
	}
	return nil
}