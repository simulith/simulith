package secretsmanager

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awssecretsmanager "github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "secret-crud-lifecycle", run: scenarioSecretCRUDLifecycle},
	{name: "get-secret-value", run: scenarioGetSecretValue},
	{name: "secret-tags", run: scenarioSecretTags},
}

func scenarioSecretCRUDLifecycle(env *env) error {
	name := env.secretName("crud")
	value := "verify-secret-value"
	defer env.cleanupAWS(name)

	createIn := &awssecretsmanager.CreateSecretInput{
		Name:         aws.String(name),
		SecretString: aws.String(value),
		Description:  aws.String("simulith verify"),
	}
	simCreate, err := env.sim.CreateSecret(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("simulith create secret: %w", err)
	}
	if aws.ToString(simCreate.Name) != name {
		return fmt.Errorf("simulith: create name mismatch")
	}

	simGet, err := env.sim.GetSecretValue(env.ctx, &awssecretsmanager.GetSecretValueInput{
		SecretId: aws.String(name),
	})
	if err != nil {
		return fmt.Errorf("simulith get secret value: %w", err)
	}
	if aws.ToString(simGet.SecretString) != value {
		return fmt.Errorf("simulith: secret string mismatch")
	}

	if _, err := env.findSecret(env.sim, name); err != nil {
		return fmt.Errorf("simulith list secrets: %w", err)
	}

	if env.skipAWS {
		if _, err := env.sim.DeleteSecret(env.ctx, forceDeleteInput(name)); err != nil {
			return fmt.Errorf("simulith delete secret: %w", err)
		}
		return assertSecretGoneSim(env, name)
	}

	awsCreate, err := env.aws.CreateSecret(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("aws create secret: %w", err)
	}
	env.registerAWSSecret(name)
	if err := compareOutputs(awsCreate, simCreate); err != nil {
		return err
	}

	awsGet, err := env.aws.GetSecretValue(env.ctx, &awssecretsmanager.GetSecretValueInput{
		SecretId: aws.String(name),
	})
	if err != nil {
		return fmt.Errorf("aws get secret value: %w", err)
	}
	if err := compareOutputs(awsGet, simGet); err != nil {
		return err
	}

	if err := env.waitForSecretListed(env.aws, name); err != nil {
		return fmt.Errorf("aws list secrets: %w", err)
	}

	if _, err := env.aws.DeleteSecret(env.ctx, forceDeleteInput(name)); err != nil {
		return fmt.Errorf("aws delete secret: %w", err)
	}
	env.untrackAWSSecret(name)

	if _, err := env.sim.DeleteSecret(env.ctx, forceDeleteInput(name)); err != nil {
		return fmt.Errorf("simulith delete secret: %w", err)
	}

	if err := assertSecretGoneSim(env, name); err != nil {
		return err
	}
	return assertSecretGoneAWS(env, name)
}

func scenarioGetSecretValue(env *env) error {
	name := env.secretName("get-value")
	value := "parity-get-secret-value"
	defer env.cleanupAWS(name)

	createIn := &awssecretsmanager.CreateSecretInput{
		Name:         aws.String(name),
		SecretString: aws.String(value),
	}
	if _, err := env.sim.CreateSecret(env.ctx, createIn); err != nil {
		return fmt.Errorf("simulith create secret: %w", err)
	}

	simOut, err := env.sim.GetSecretValue(env.ctx, &awssecretsmanager.GetSecretValueInput{
		SecretId: aws.String(name),
	})
	if err != nil {
		return fmt.Errorf("simulith get secret value: %w", err)
	}

	if env.skipAWS {
		if _, err := env.sim.DeleteSecret(env.ctx, forceDeleteInput(name)); err != nil {
			return fmt.Errorf("simulith delete secret: %w", err)
		}
		return nil
	}

	if _, err := env.aws.CreateSecret(env.ctx, createIn); err != nil {
		return fmt.Errorf("aws create secret: %w", err)
	}
	env.registerAWSSecret(name)

	awsOut, err := env.aws.GetSecretValue(env.ctx, &awssecretsmanager.GetSecretValueInput{
		SecretId: aws.String(name),
	})
	if err != nil {
		return fmt.Errorf("aws get secret value: %w", err)
	}
	if err := compareOutputs(awsOut, simOut); err != nil {
		return err
	}

	if _, err := env.aws.DeleteSecret(env.ctx, forceDeleteInput(name)); err != nil {
		return fmt.Errorf("aws delete secret: %w", err)
	}
	env.untrackAWSSecret(name)

	if _, err := env.sim.DeleteSecret(env.ctx, forceDeleteInput(name)); err != nil {
		return fmt.Errorf("simulith delete secret: %w", err)
	}
	return nil
}

func scenarioSecretTags(env *env) error {
	name := env.secretName("tags")
	defer env.cleanupAWS(name)

	createIn := &awssecretsmanager.CreateSecretInput{
		Name:         aws.String(name),
		SecretString: aws.String("verify-tagged-secret"),
	}
	tagIn := &awssecretsmanager.TagResourceInput{
		SecretId: aws.String(name),
		Tags: []types.Tag{
			{Key: aws.String("simulith-verify"), Value: aws.String("secret-tags")},
		},
	}
	untagIn := &awssecretsmanager.UntagResourceInput{
		SecretId: aws.String(name),
		TagKeys:  []string{"simulith-verify"},
	}

	if _, err := env.sim.CreateSecret(env.ctx, createIn); err != nil {
		return fmt.Errorf("simulith create secret: %w", err)
	}
	if _, err := env.sim.TagResource(env.ctx, tagIn); err != nil {
		return fmt.Errorf("simulith tag resource: %w", err)
	}
	if err := env.waitForSecretTag(env.sim, name, "simulith-verify", "secret-tags", true); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}

	if _, err := env.sim.UntagResource(env.ctx, untagIn); err != nil {
		return fmt.Errorf("simulith untag resource: %w", err)
	}
	if err := env.waitForSecretTag(env.sim, name, "simulith-verify", "secret-tags", false); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}

	if env.skipAWS {
		if _, err := env.sim.DeleteSecret(env.ctx, forceDeleteInput(name)); err != nil {
			return fmt.Errorf("simulith delete secret: %w", err)
		}
		return nil
	}

	if _, err := env.aws.CreateSecret(env.ctx, createIn); err != nil {
		return fmt.Errorf("aws create secret: %w", err)
	}
	env.registerAWSSecret(name)

	if _, err := env.aws.TagResource(env.ctx, tagIn); err != nil {
		return fmt.Errorf("aws tag resource: %w", err)
	}
	if err := env.waitForSecretTag(env.aws, name, "simulith-verify", "secret-tags", true); err != nil {
		return fmt.Errorf("aws: %w", err)
	}

	if _, err := env.aws.UntagResource(env.ctx, untagIn); err != nil {
		return fmt.Errorf("aws untag resource: %w", err)
	}
	if err := env.waitForSecretTag(env.aws, name, "simulith-verify", "secret-tags", false); err != nil {
		return fmt.Errorf("aws: %w", err)
	}

	if _, err := env.aws.DeleteSecret(env.ctx, forceDeleteInput(name)); err != nil {
		return fmt.Errorf("aws delete secret: %w", err)
	}
	env.untrackAWSSecret(name)

	if _, err := env.sim.DeleteSecret(env.ctx, forceDeleteInput(name)); err != nil {
		return fmt.Errorf("simulith delete secret: %w", err)
	}
	return nil
}

// waitForSecretTag polls ListSecrets until the tag matches. AWS updates that list
// after TagResource / UntagResource, so a single read can miss the change.
func (env *env) waitForSecretTag(client *awssecretsmanager.Client, name, key, value string, want bool) error {
	deadline := time.Now().Add(15 * time.Second)
	var last []types.Tag
	var lastErr error
	for {
		tags, err := env.listSecretTags(client, name)
		if err != nil {
			lastErr = err
		} else if hasTag(tags, key, value) == want {
			return nil
		} else {
			last = tags
			lastErr = nil
		}
		if !time.Now().Before(deadline) {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if lastErr != nil {
		return lastErr
	}
	if want {
		return fmt.Errorf("tag %s=%s not present after TagResource (saw %d tags)", key, value, len(last))
	}
	return fmt.Errorf("tag %s=%s still present after UntagResource", key, value)
}

// listSecretTags returns the tags ListSecrets reports for one secret.
func (env *env) listSecretTags(client *awssecretsmanager.Client, name string) ([]types.Tag, error) {
	entry, err := env.findSecret(client, name)
	if err != nil {
		return nil, err
	}
	return entry.Tags, nil
}

// waitForSecretListed polls ListSecrets until name appears. AWS can lag CreateSecret.
func (env *env) waitForSecretListed(client *awssecretsmanager.Client, name string) error {
	deadline := time.Now().Add(30 * time.Second)
	var lastErr error
	for {
		if _, err := env.findSecret(client, name); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if !time.Now().Before(deadline) {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if lastErr != nil {
		return lastErr
	}
	return fmt.Errorf("secret %q not in list", name)
}

// findSecret walks ListSecrets pages. An AWS account holds more secrets than one
// page, so a single call can miss the one the scenario created.
func (env *env) findSecret(client *awssecretsmanager.Client, name string) (*types.SecretListEntry, error) {
	var next *string
	for {
		out, err := client.ListSecrets(env.ctx, &awssecretsmanager.ListSecretsInput{NextToken: next})
		if err != nil {
			return nil, err
		}
		for _, entry := range out.SecretList {
			if aws.ToString(entry.Name) == name {
				return &entry, nil
			}
		}
		if aws.ToString(out.NextToken) == "" {
			return nil, fmt.Errorf("secret %q not in list", name)
		}
		next = out.NextToken
	}
}

func hasTag(tags []types.Tag, key, value string) bool {
	for _, tag := range tags {
		if aws.ToString(tag.Key) == key && aws.ToString(tag.Value) == value {
			return true
		}
	}
	return false
}

func forceDeleteInput(name string) *awssecretsmanager.DeleteSecretInput {
	return &awssecretsmanager.DeleteSecretInput{
		SecretId:                   aws.String(name),
		ForceDeleteWithoutRecovery: aws.Bool(true),
	}
}

func assertSecretGoneSim(env *env, name string) error {
	_, err := env.sim.GetSecretValue(env.ctx, &awssecretsmanager.GetSecretValueInput{
		SecretId: aws.String(name),
	})
	if err == nil {
		return fmt.Errorf("simulith: expected secret not found after delete")
	}
	var notFound *types.ResourceNotFoundException
	if !errors.As(err, &notFound) {
		return fmt.Errorf("simulith get after delete: %w", err)
	}
	return nil
}

func assertSecretGoneAWS(env *env, name string) error {
	deadline := time.Now().Add(30 * time.Second)
	for {
		_, err := env.aws.GetSecretValue(env.ctx, &awssecretsmanager.GetSecretValueInput{
			SecretId: aws.String(name),
		})
		if err == nil {
			return fmt.Errorf("aws: expected secret not found after delete")
		}
		var notFound *types.ResourceNotFoundException
		if errors.As(err, &notFound) {
			return nil
		}
		if secretPendingDeletion(err) {
			if time.Now().Before(deadline) {
				time.Sleep(500 * time.Millisecond)
				continue
			}
			return fmt.Errorf("aws get after delete: secret still pending deletion")
		}
		return fmt.Errorf("aws get after delete: %w", err)
	}
}

func secretPendingDeletion(err error) bool {
	var invalid *types.InvalidRequestException
	if errors.As(err, &invalid) {
		return strings.Contains(strings.ToLower(invalid.ErrorMessage()), "marked for deletion")
	}
	return strings.Contains(strings.ToLower(err.Error()), "marked for deletion")
}

func (env *env) cleanupAWS(name string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil || name == "" {
		return
	}
	_, err := env.aws.DeleteSecret(env.ctx, forceDeleteInput(name))
	if err != nil {
		var notFound *types.ResourceNotFoundException
		if errors.As(err, &notFound) {
			env.untrackAWSSecret(name)
			return
		}
		fmt.Fprintf(env.output, "  warn: could not delete AWS secret %q: %v\n", name, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, name)
		}
		return
	}
	env.untrackAWSSecret(name)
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
	ok, diff, detail := compare.EqualSecretsManagerWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
