package kms

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awskms "github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/aws/aws-sdk-go-v2/service/kms/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "cmk-alias-lifecycle", run: scenarioCMKAliasLifecycle},
	{name: "encrypt-decrypt-roundtrip", run: scenarioEncryptDecryptRoundtrip},
	{name: "update-alias", run: scenarioUpdateAlias},
}

func createKeyInput(description string) *awskms.CreateKeyInput {
	return &awskms.CreateKeyInput{
		Description: aws.String(description),
		KeyUsage:    types.KeyUsageTypeEncryptDecrypt,
		KeySpec:     types.KeySpecSymmetricDefault,
	}
}

func scenarioCMKAliasLifecycle(env *env) error {
	aliasName := env.aliasName("cmk")
	desc := "simulith verify kms alias lifecycle"

	createIn := createKeyInput(desc)
	simCreate, err := env.sim.CreateKey(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("simulith create key: %w", err)
	}
	keyID := aws.ToString(simCreate.KeyMetadata.KeyId)
	if keyID == "" {
		return fmt.Errorf("simulith: missing key id")
	}

	if _, err := env.sim.CreateAlias(env.ctx, &awskms.CreateAliasInput{
		AliasName:   aws.String(aliasName),
		TargetKeyId: aws.String(keyID),
	}); err != nil {
		return fmt.Errorf("simulith create alias: %w", err)
	}

	simDescribe, err := env.sim.DescribeKey(env.ctx, &awskms.DescribeKeyInput{
		KeyId: aws.String(aliasName),
	})
	if err != nil {
		return fmt.Errorf("simulith describe key by alias: %w", err)
	}

	simList, err := env.sim.ListAliases(env.ctx, &awskms.ListAliasesInput{
		KeyId: aws.String(keyID),
	})
	if err != nil {
		return fmt.Errorf("simulith list aliases: %w", err)
	}
	if !aliasInList(simList.Aliases, aliasName) {
		return fmt.Errorf("simulith: alias %q not in list", aliasName)
	}

	if err := assertKMSGovernanceOps(env, env.sim, keyID, aliasName); err != nil {
		return fmt.Errorf("simulith kms governance: %w", err)
	}

	if env.skipAWS {
		if err := simCleanupKey(env, keyID, aliasName); err != nil {
			return err
		}
		return nil
	}

	awsCreate, err := env.aws.CreateKey(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("aws create key: %w", err)
	}
	awsKeyID := aws.ToString(awsCreate.KeyMetadata.KeyId)
	env.registerAWSKey(awsKeyID, "")

	if err := compareOutputs(awsCreate, simCreate); err != nil {
		return err
	}

	if _, err := env.aws.CreateAlias(env.ctx, &awskms.CreateAliasInput{
		AliasName:   aws.String(aliasName),
		TargetKeyId: aws.String(awsKeyID),
	}); err != nil {
		return fmt.Errorf("aws create alias: %w", err)
	}
	env.awsKeys[len(env.awsKeys)-1].aliasName = aliasName

	awsDescribe, err := env.aws.DescribeKey(env.ctx, &awskms.DescribeKeyInput{
		KeyId: aws.String(aliasName),
	})
	if err != nil {
		return fmt.Errorf("aws describe key by alias: %w", err)
	}
	if err := compareOutputs(awsDescribe, simDescribe); err != nil {
		return err
	}
	if err := compareKMSGovernanceOps(env, keyID, awsKeyID); err != nil {
		return err
	}

	if err := cleanupAWSKey(env, awsKeyID, aliasName); err != nil {
		return err
	}
	env.untrackAWSKey(awsKeyID)
	return nil
}

func scenarioEncryptDecryptRoundtrip(env *env) error {
	plaintext := []byte("simulith-verify-kms-roundtrip")
	desc := "simulith verify encrypt decrypt"

	createIn := createKeyInput(desc)
	simCreate, err := env.sim.CreateKey(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("simulith create key: %w", err)
	}
	keyID := aws.ToString(simCreate.KeyMetadata.KeyId)
	if keyID == "" {
		return fmt.Errorf("simulith: missing key id")
	}

	if err := assertEncryptDecryptRoundtrip(env.ctx, env.sim, keyID, plaintext); err != nil {
		return fmt.Errorf("simulith roundtrip: %w", err)
	}

	if env.skipAWS {
		return nil
	}

	awsCreate, err := env.aws.CreateKey(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("aws create key: %w", err)
	}
	awsKeyID := aws.ToString(awsCreate.KeyMetadata.KeyId)
	env.registerAWSKey(awsKeyID, "")

	if err := compareOutputs(awsCreate, simCreate); err != nil {
		return err
	}

	if err := assertEncryptDecryptRoundtrip(env.ctx, env.aws, awsKeyID, plaintext); err != nil {
		return fmt.Errorf("aws roundtrip: %w", err)
	}

	if err := cleanupAWSKey(env, awsKeyID, ""); err != nil {
		return err
	}
	env.untrackAWSKey(awsKeyID)
	return nil
}

func scenarioUpdateAlias(env *env) error {
	aliasName := env.aliasName("repoint")
	createIn := createKeyInput("simulith verify update alias")

	simFrom, err := env.sim.CreateKey(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("simulith create source key: %w", err)
	}
	fromID := aws.ToString(simFrom.KeyMetadata.KeyId)
	simTo, err := env.sim.CreateKey(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("simulith create target key: %w", err)
	}
	toID := aws.ToString(simTo.KeyMetadata.KeyId)
	if fromID == "" || toID == "" {
		return fmt.Errorf("simulith: missing key id")
	}

	if _, err := env.sim.CreateAlias(env.ctx, &awskms.CreateAliasInput{
		AliasName:   aws.String(aliasName),
		TargetKeyId: aws.String(fromID),
	}); err != nil {
		return fmt.Errorf("simulith create alias: %w", err)
	}
	if _, err := env.sim.UpdateAlias(env.ctx, &awskms.UpdateAliasInput{
		AliasName:   aws.String(aliasName),
		TargetKeyId: aws.String(toID),
	}); err != nil {
		return fmt.Errorf("simulith update alias: %w", err)
	}
	simDesc, err := env.sim.DescribeKey(env.ctx, &awskms.DescribeKeyInput{KeyId: aws.String(aliasName)})
	if err != nil {
		return fmt.Errorf("simulith describe alias: %w", err)
	}
	if got := aws.ToString(simDesc.KeyMetadata.KeyId); got != toID {
		return fmt.Errorf("simulith: alias points at %s, want %s", got, toID)
	}

	if env.skipAWS {
		if err := simCleanupKey(env, fromID, ""); err != nil {
			return err
		}
		return simCleanupKey(env, toID, aliasName)
	}

	awsFrom, err := env.aws.CreateKey(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("aws create source key: %w", err)
	}
	awsFromID := aws.ToString(awsFrom.KeyMetadata.KeyId)
	env.registerAWSKey(awsFromID, "")
	awsTo, err := env.aws.CreateKey(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("aws create target key: %w", err)
	}
	awsToID := aws.ToString(awsTo.KeyMetadata.KeyId)
	env.registerAWSKey(awsToID, aliasName)

	if _, err := env.aws.CreateAlias(env.ctx, &awskms.CreateAliasInput{
		AliasName:   aws.String(aliasName),
		TargetKeyId: aws.String(awsFromID),
	}); err != nil {
		return fmt.Errorf("aws create alias: %w", err)
	}
	if _, err := env.aws.UpdateAlias(env.ctx, &awskms.UpdateAliasInput{
		AliasName:   aws.String(aliasName),
		TargetKeyId: aws.String(awsToID),
	}); err != nil {
		return fmt.Errorf("aws update alias: %w", err)
	}
	awsDesc, err := env.aws.DescribeKey(env.ctx, &awskms.DescribeKeyInput{KeyId: aws.String(aliasName)})
	if err != nil {
		return fmt.Errorf("aws describe alias: %w", err)
	}
	if got := aws.ToString(awsDesc.KeyMetadata.KeyId); got != awsToID {
		return fmt.Errorf("aws: alias points at %s, want %s", got, awsToID)
	}

	if err := cleanupAWSKey(env, awsFromID, ""); err != nil {
		return err
	}
	env.untrackAWSKey(awsFromID)
	if err := cleanupAWSKey(env, awsToID, aliasName); err != nil {
		return err
	}
	env.untrackAWSKey(awsToID)
	if err := simCleanupKey(env, fromID, ""); err != nil {
		return err
	}
	return simCleanupKey(env, toID, aliasName)
}

func assertEncryptDecryptRoundtrip(ctx context.Context, client *awskms.Client, keyID string, plaintext []byte) error {
	encOut, err := client.Encrypt(ctx, &awskms.EncryptInput{
		KeyId:     aws.String(keyID),
		Plaintext: plaintext,
	})
	if err != nil {
		return fmt.Errorf("encrypt: %w", err)
	}
	blob := encOut.CiphertextBlob
	if len(blob) == 0 {
		return fmt.Errorf("encrypt: empty ciphertext")
	}

	decOut, err := client.Decrypt(ctx, &awskms.DecryptInput{
		CiphertextBlob: blob,
		KeyId:          aws.String(keyID),
	})
	if err != nil {
		return fmt.Errorf("decrypt: %w", err)
	}
	if !bytes.Equal(decOut.Plaintext, plaintext) {
		return fmt.Errorf("decrypt: plaintext mismatch")
	}
	return nil
}

func assertKMSGovernanceOps(env *env, client *awskms.Client, keyID, aliasName string) error {
	if _, err := client.GetKeyPolicy(env.ctx, &awskms.GetKeyPolicyInput{
		KeyId:      aws.String(keyID),
		PolicyName: aws.String("default"),
	}); err != nil {
		return fmt.Errorf("GetKeyPolicy: %w", err)
	}
	if _, err := client.EnableKeyRotation(env.ctx, &awskms.EnableKeyRotationInput{
		KeyId: aws.String(keyID),
	}); err != nil {
		return fmt.Errorf("EnableKeyRotation: %w", err)
	}
	rotOut, err := client.GetKeyRotationStatus(env.ctx, &awskms.GetKeyRotationStatusInput{
		KeyId: aws.String(keyID),
	})
	if err != nil {
		return fmt.Errorf("GetKeyRotationStatus: %w", err)
	}
	if !rotOut.KeyRotationEnabled {
		return fmt.Errorf("GetKeyRotationStatus: expected rotation enabled")
	}
	tagKey := "simulith-verify"
	tagVal := "kms-depth"
	if _, err := client.TagResource(env.ctx, &awskms.TagResourceInput{
		KeyId: aws.String(keyID),
		Tags: []types.Tag{
			{TagKey: aws.String(tagKey), TagValue: aws.String(tagVal)},
		},
	}); err != nil {
		return fmt.Errorf("TagResource: %w", err)
	}
	listTags, err := client.ListResourceTags(env.ctx, &awskms.ListResourceTagsInput{
		KeyId: aws.String(keyID),
	})
	if err != nil {
		return fmt.Errorf("ListResourceTags: %w", err)
	}
	if !tagPresent(listTags.Tags, tagKey, tagVal) {
		return fmt.Errorf("ListResourceTags: missing tag %s=%s", tagKey, tagVal)
	}
	if _, err := client.UntagResource(env.ctx, &awskms.UntagResourceInput{
		KeyId:   aws.String(keyID),
		TagKeys: []string{tagKey},
	}); err != nil {
		return fmt.Errorf("UntagResource: %w", err)
	}
	return nil
}

func compareKMSGovernanceOps(env *env, simKeyID, awsKeyID string) error {
	simPolicy, err := env.sim.GetKeyPolicy(env.ctx, &awskms.GetKeyPolicyInput{
		KeyId: aws.String(simKeyID), PolicyName: aws.String("default"),
	})
	if err != nil {
		return fmt.Errorf("simulith GetKeyPolicy: %w", err)
	}
	awsPolicy, err := env.aws.GetKeyPolicy(env.ctx, &awskms.GetKeyPolicyInput{
		KeyId: aws.String(awsKeyID), PolicyName: aws.String("default"),
	})
	if err != nil {
		return fmt.Errorf("aws GetKeyPolicy: %w", err)
	}
	if err := compareOutputs(awsPolicy, simPolicy); err != nil {
		return fmt.Errorf("GetKeyPolicy: %w", err)
	}

	if _, err := env.aws.EnableKeyRotation(env.ctx, &awskms.EnableKeyRotationInput{KeyId: aws.String(awsKeyID)}); err != nil {
		return fmt.Errorf("aws EnableKeyRotation: %w", err)
	}

	simRot, err := env.sim.GetKeyRotationStatus(env.ctx, &awskms.GetKeyRotationStatusInput{KeyId: aws.String(simKeyID)})
	if err != nil {
		return fmt.Errorf("simulith GetKeyRotationStatus: %w", err)
	}
	awsRot, err := env.aws.GetKeyRotationStatus(env.ctx, &awskms.GetKeyRotationStatusInput{KeyId: aws.String(awsKeyID)})
	if err != nil {
		return fmt.Errorf("aws GetKeyRotationStatus: %w", err)
	}
	if err := compareOutputs(awsRot, simRot); err != nil {
		return fmt.Errorf("GetKeyRotationStatus: %w", err)
	}
	return nil
}

func simCleanupKey(env *env, keyID, aliasName string) error {
	if aliasName != "" {
		if _, err := env.sim.DeleteAlias(env.ctx, &awskms.DeleteAliasInput{
			AliasName: aws.String(aliasName),
		}); err != nil {
			return fmt.Errorf("simulith DeleteAlias: %w", err)
		}
	}
	if _, err := env.sim.ScheduleKeyDeletion(env.ctx, &awskms.ScheduleKeyDeletionInput{
		KeyId:               aws.String(keyID),
		PendingWindowInDays: aws.Int32(7),
	}); err != nil {
		return fmt.Errorf("simulith ScheduleKeyDeletion: %w", err)
	}
	return nil
}

func tagPresent(tags []types.Tag, key, val string) bool {
	for _, t := range tags {
		if aws.ToString(t.TagKey) == key && aws.ToString(t.TagValue) == val {
			return true
		}
	}
	return false
}

func aliasInList(list []types.AliasListEntry, aliasName string) bool {
	for _, item := range list {
		if aws.ToString(item.AliasName) == aliasName {
			return true
		}
	}
	return false
}

func (env *env) cleanupAWSKey(keyID, aliasName string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil {
		return
	}
	if keyID == "" && aliasName != "" {
		for _, item := range env.awsKeys {
			if item.aliasName == aliasName {
				keyID = item.keyID
				break
			}
		}
	}
	if keyID == "" {
		return
	}
	if err := cleanupAWSKey(env, keyID, aliasName); err != nil {
		fmt.Fprintf(env.output, "  warn: could not delete AWS KMS key %q: %v\n", keyID, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, keyID)
		}
		return
	}
	env.untrackAWSKey(keyID)
}

func cleanupAWSKey(env *env, keyID, aliasName string) error {
	if env.skipAWS || env.aws == nil || keyID == "" {
		return nil
	}
	if aliasName != "" {
		if _, err := env.aws.DeleteAlias(env.ctx, &awskms.DeleteAliasInput{
			AliasName: aws.String(aliasName),
		}); err != nil {
			var notFound *types.NotFoundException
			if !errors.As(err, &notFound) {
				return fmt.Errorf("delete alias: %w", err)
			}
		}
	}
	_, err := env.aws.ScheduleKeyDeletion(env.ctx, &awskms.ScheduleKeyDeletionInput{
		KeyId:               aws.String(keyID),
		PendingWindowInDays: aws.Int32(7),
	})
	if err != nil {
		var notFound *types.NotFoundException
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
	ok, diff, detail := compare.EqualKMSWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
