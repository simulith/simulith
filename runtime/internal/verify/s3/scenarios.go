package s3

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	awssns "github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/smithy-go"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

var allScenarios = []scenario{
	{name: "create-list-delete-bucket", run: scenarioCreateListDeleteBucket},
	{name: "put-get-object", run: scenarioPutGetObject},
	{name: "head-object", run: scenarioHeadObject},
	{name: "delete-object", run: scenarioDeleteObject},
	{name: "list-objects-v2-prefix", run: scenarioListObjectsV2Prefix},
	{name: "object-round-trip", run: scenarioObjectRoundTrip},
	{name: "bucket-state-config", run: scenarioBucketStateConfig},
	{name: "list-object-versions", run: scenarioListObjectVersions},
	{name: "copy-delete-multipart", run: scenarioCopyDeleteMultipart},
	{name: "notifications-list-objects-v1", run: scenarioNotificationsListObjectsV1},
	{name: "missing-bucket", run: scenarioMissingBucket},
}

// ── bucket lifecycle ──────────────────────────────────────────────────────────

func scenarioCreateListDeleteBucket(env *env) error {
	bucket := env.bucketName("lifecycle")
	defer env.cleanupAWSBucket(bucket)

	if err := createBucketBoth(env, bucket); err != nil {
		return err
	}

	simList, err := env.sim.ListBuckets(env.ctx, &awss3.ListBucketsInput{})
	if err != nil {
		return fmt.Errorf("simulith list buckets: %w", err)
	}
	if !bucketInList(simList.Buckets, bucket) {
		return fmt.Errorf("simulith: bucket %q not found in ListBuckets", bucket)
	}

	if env.skipAWS {
		return deleteBucketBoth(env, bucket)
	}

	awsList, err := env.aws.ListBuckets(env.ctx, &awss3.ListBucketsInput{})
	if err != nil {
		return fmt.Errorf("aws list buckets: %w", err)
	}
	if !bucketInList(awsList.Buckets, bucket) {
		return fmt.Errorf("aws: bucket %q not found in ListBuckets", bucket)
	}

	return deleteBucketBoth(env, bucket)
}

// ── object operations ─────────────────────────────────────────────────────────

func scenarioPutGetObject(env *env) error {
	bucket := env.bucketName("put-get")
	defer env.cleanupAWSBucket(bucket)

	if err := createBucketBoth(env, bucket); err != nil {
		return err
	}

	key := "verify/put-get.txt"
	body := []byte("hello simulith verify")
	if err := putObjectBoth(env, bucket, key, body); err != nil {
		return err
	}

	simOut, err := env.sim.GetObject(env.ctx, &awss3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("simulith get object: %w", err)
	}
	simBody, _ := io.ReadAll(simOut.Body)
	_ = simOut.Body.Close()

	if env.skipAWS {
		if !bytes.Equal(simBody, body) {
			return fmt.Errorf("simulith: body mismatch: got %q, want %q", simBody, body)
		}
		return nil
	}

	awsOut, err := env.aws.GetObject(env.ctx, &awss3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("aws get object: %w", err)
	}
	awsBody, _ := io.ReadAll(awsOut.Body)
	_ = awsOut.Body.Close()

	if !bytes.Equal(awsBody, simBody) {
		return fmt.Errorf("body mismatch: aws=%q simulith=%q", awsBody, simBody)
	}
	return nil
}

func scenarioHeadObject(env *env) error {
	bucket := env.bucketName("head")
	defer env.cleanupAWSBucket(bucket)

	if err := createBucketBoth(env, bucket); err != nil {
		return err
	}

	key := "verify/head.txt"
	body := []byte("head object body")
	if err := putObjectBoth(env, bucket, key, body); err != nil {
		return err
	}

	simHead, err := env.sim.HeadObject(env.ctx, &awss3.HeadObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("simulith head object: %w", err)
	}
	if aws.ToInt64(simHead.ContentLength) != int64(len(body)) {
		return fmt.Errorf("simulith: content-length %d, want %d", aws.ToInt64(simHead.ContentLength), len(body))
	}

	if env.skipAWS {
		return nil
	}

	awsHead, err := env.aws.HeadObject(env.ctx, &awss3.HeadObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("aws head object: %w", err)
	}
	if aws.ToInt64(awsHead.ContentLength) != aws.ToInt64(simHead.ContentLength) {
		return fmt.Errorf("content-length mismatch: aws=%d simulith=%d",
			aws.ToInt64(awsHead.ContentLength), aws.ToInt64(simHead.ContentLength))
	}
	return nil
}

func scenarioDeleteObject(env *env) error {
	bucket := env.bucketName("delete-obj")
	defer env.cleanupAWSBucket(bucket)

	if err := createBucketBoth(env, bucket); err != nil {
		return err
	}

	key := "verify/delete.txt"
	if err := putObjectBoth(env, bucket, key, []byte("to-delete")); err != nil {
		return err
	}

	if _, err := env.sim.DeleteObject(env.ctx, &awss3.DeleteObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}); err != nil {
		return fmt.Errorf("simulith delete object: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.DeleteObject(env.ctx, &awss3.DeleteObjectInput{
			Bucket: aws.String(bucket),
			Key:    aws.String(key),
		}); err != nil {
			return fmt.Errorf("aws delete object: %w", err)
		}
	}

	_, err := env.sim.HeadObject(env.ctx, &awss3.HeadObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err == nil {
		return fmt.Errorf("simulith: object still exists after delete")
	}
	return nil
}

func scenarioListObjectsV2Prefix(env *env) error {
	bucket := env.bucketName("list-prefix")
	defer env.cleanupAWSBucket(bucket)

	if err := createBucketBoth(env, bucket); err != nil {
		return err
	}

	keys := []string{"app/config.json", "app/settings.json", "other/file.txt"}
	for _, k := range keys {
		if err := putObjectBoth(env, bucket, k, []byte("data-"+k)); err != nil {
			return err
		}
	}

	simOut, err := env.sim.ListObjectsV2(env.ctx, &awss3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String("app/"),
	})
	if err != nil {
		return fmt.Errorf("simulith list objects v2: %w", err)
	}
	if env.skipAWS {
		if len(simOut.Contents) != 2 {
			return fmt.Errorf("simulith: expected 2 objects under app/, got %d", len(simOut.Contents))
		}
		return nil
	}

	awsOut, err := env.aws.ListObjectsV2(env.ctx, &awss3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String("app/"),
	})
	if err != nil {
		return fmt.Errorf("aws list objects v2: %w", err)
	}
	return compareListOutputs(awsOut, simOut)
}

// scenarioObjectRoundTrip is a full put → get → head → delete cycle.
func scenarioObjectRoundTrip(env *env) error {
	bucket := env.bucketName("round-trip")
	defer env.cleanupAWSBucket(bucket)

	if err := createBucketBoth(env, bucket); err != nil {
		return err
	}

	key := "verify/round-trip.json"
	body := []byte(`{"service":"s3","test":"round-trip"}`)
	contentType := "application/json"

	putIn := &awss3.PutObjectInput{
		Bucket:      aws.String(bucket),
		Key:         aws.String(key),
		Body:        bytes.NewReader(body),
		ContentType: aws.String(contentType),
	}
	if _, err := env.sim.PutObject(env.ctx, putIn); err != nil {
		return fmt.Errorf("simulith put object: %w", err)
	}
	if !env.skipAWS {
		putIn.Body = bytes.NewReader(body)
		if _, err := env.aws.PutObject(env.ctx, putIn); err != nil {
			return fmt.Errorf("aws put object: %w", err)
		}
		env.registerAWSBucket(bucket)
	}

	getOut, err := env.sim.GetObject(env.ctx, &awss3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("simulith get object: %w", err)
	}
	got, _ := io.ReadAll(getOut.Body)
	_ = getOut.Body.Close()

	if !bytes.Equal(got, body) {
		return fmt.Errorf("simulith: round-trip body mismatch")
	}
	if env.skipAWS {
		return nil
	}

	awsGet, err := env.aws.GetObject(env.ctx, &awss3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("aws get object: %w", err)
	}
	awsGot, _ := io.ReadAll(awsGet.Body)
	_ = awsGet.Body.Close()

	if !bytes.Equal(awsGot, got) {
		return fmt.Errorf("round-trip body mismatch: aws=%d bytes simulith=%d bytes", len(awsGot), len(got))
	}
	return nil
}

func scenarioListObjectVersions(env *env) error {
	bucket := env.bucketName("obj-ver")
	defer env.cleanupAWSBucket(bucket)
	if err := createBucketBoth(env, bucket); err != nil {
		return err
	}

	verIn := &awss3.PutBucketVersioningInput{
		Bucket: aws.String(bucket),
		VersioningConfiguration: &types.VersioningConfiguration{
			Status: types.BucketVersioningStatusEnabled,
		},
	}
	if _, err := env.sim.PutBucketVersioning(env.ctx, verIn); err != nil {
		return fmt.Errorf("simulith put versioning: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.PutBucketVersioning(env.ctx, verIn); err != nil {
			return fmt.Errorf("aws put versioning: %w", err)
		}
	}

	if err := putObjectBoth(env, bucket, "demo.tfstate", []byte("state")); err != nil {
		return err
	}

	simList, err := env.sim.ListObjectVersions(env.ctx, &awss3.ListObjectVersionsInput{Bucket: aws.String(bucket)})
	if err != nil {
		return fmt.Errorf("simulith list versions: %w", err)
	}
	if len(simList.Versions) != 1 {
		return fmt.Errorf("simulith versions=%d want 1", len(simList.Versions))
	}
	simVID := aws.ToString(simList.Versions[0].VersionId)
	if simVID == "" || simVID == "null" {
		return fmt.Errorf("simulith version id %q", simVID)
	}
	if _, err := env.sim.DeleteObjects(env.ctx, &awss3.DeleteObjectsInput{
		Bucket: aws.String(bucket),
		Delete: &types.Delete{
			Quiet:   aws.Bool(true),
			Objects: []types.ObjectIdentifier{{Key: aws.String("demo.tfstate"), VersionId: aws.String(simVID)}},
		},
	}); err != nil {
		return fmt.Errorf("simulith delete version: %w", err)
	}

	if env.skipAWS {
		return deleteBucketBoth(env, bucket)
	}

	awsList, err := env.aws.ListObjectVersions(env.ctx, &awss3.ListObjectVersionsInput{Bucket: aws.String(bucket)})
	if err != nil {
		return fmt.Errorf("aws list versions: %w", err)
	}
	if len(awsList.Versions) < 1 {
		return fmt.Errorf("aws versions empty")
	}
	awsVID := aws.ToString(awsList.Versions[0].VersionId)
	if _, err := env.aws.DeleteObjects(env.ctx, &awss3.DeleteObjectsInput{
		Bucket: aws.String(bucket),
		Delete: &types.Delete{
			Quiet:   aws.Bool(true),
			Objects: []types.ObjectIdentifier{{Key: aws.String("demo.tfstate"), VersionId: aws.String(awsVID)}},
		},
	}); err != nil {
		return fmt.Errorf("aws delete version: %w", err)
	}
	return deleteBucketBoth(env, bucket)
}

func scenarioBucketStateConfig(env *env) error {
	bucket := env.bucketName("state-cfg")
	defer env.cleanupAWSBucket(bucket)
	if err := createBucketBoth(env, bucket); err != nil {
		return err
	}

	verIn := &awss3.PutBucketVersioningInput{
		Bucket: aws.String(bucket),
		VersioningConfiguration: &types.VersioningConfiguration{
			Status: types.BucketVersioningStatusEnabled,
		},
	}
	if _, err := env.sim.PutBucketVersioning(env.ctx, verIn); err != nil {
		return fmt.Errorf("simulith put versioning: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.PutBucketVersioning(env.ctx, verIn); err != nil {
			return fmt.Errorf("aws put versioning: %w", err)
		}
	}
	simVer, err := env.sim.GetBucketVersioning(env.ctx, &awss3.GetBucketVersioningInput{Bucket: aws.String(bucket)})
	if err != nil {
		return fmt.Errorf("simulith get versioning: %w", err)
	}
	if simVer.Status != types.BucketVersioningStatusEnabled {
		return fmt.Errorf("simulith versioning status=%s", simVer.Status)
	}

	encIn := &awss3.PutBucketEncryptionInput{
		Bucket: aws.String(bucket),
		ServerSideEncryptionConfiguration: &types.ServerSideEncryptionConfiguration{
			Rules: []types.ServerSideEncryptionRule{{
				ApplyServerSideEncryptionByDefault: &types.ServerSideEncryptionByDefault{
					SSEAlgorithm: types.ServerSideEncryptionAes256,
				},
				BucketKeyEnabled: aws.Bool(true),
			}},
		},
	}
	if _, err := env.sim.PutBucketEncryption(env.ctx, encIn); err != nil {
		return fmt.Errorf("simulith put encryption: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.PutBucketEncryption(env.ctx, encIn); err != nil {
			return fmt.Errorf("aws put encryption: %w", err)
		}
	}
	simEnc, err := env.sim.GetBucketEncryption(env.ctx, &awss3.GetBucketEncryptionInput{Bucket: aws.String(bucket)})
	if err != nil {
		return fmt.Errorf("simulith get encryption: %w", err)
	}
	if len(simEnc.ServerSideEncryptionConfiguration.Rules) == 0 ||
		simEnc.ServerSideEncryptionConfiguration.Rules[0].ApplyServerSideEncryptionByDefault.SSEAlgorithm != types.ServerSideEncryptionAes256 {
		return fmt.Errorf("simulith encryption missing AES256")
	}

	lifeIn := &awss3.PutBucketLifecycleConfigurationInput{
		Bucket: aws.String(bucket),
		LifecycleConfiguration: &types.BucketLifecycleConfiguration{
			Rules: []types.LifecycleRule{{
				ID:     aws.String("cleanup-old-versions"),
				Status: types.ExpirationStatusEnabled,
				Filter: &types.LifecycleRuleFilter{Prefix: aws.String("tmp/")},
				NoncurrentVersionExpiration: &types.NoncurrentVersionExpiration{
					NoncurrentDays: aws.Int32(90),
				},
				AbortIncompleteMultipartUpload: &types.AbortIncompleteMultipartUpload{
					DaysAfterInitiation: aws.Int32(7),
				},
			}},
		},
	}
	if _, err := env.sim.PutBucketLifecycleConfiguration(env.ctx, lifeIn); err != nil {
		return fmt.Errorf("simulith put lifecycle: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.PutBucketLifecycleConfiguration(env.ctx, lifeIn); err != nil {
			return fmt.Errorf("aws put lifecycle: %w", err)
		}
	}
	simLife, err := env.sim.GetBucketLifecycleConfiguration(env.ctx, &awss3.GetBucketLifecycleConfigurationInput{Bucket: aws.String(bucket)})
	if err != nil {
		return fmt.Errorf("simulith get lifecycle: %w", err)
	}
	if len(simLife.Rules) == 0 || aws.ToString(simLife.Rules[0].ID) != "cleanup-old-versions" {
		return fmt.Errorf("simulith lifecycle rules=%v", simLife.Rules)
	}

	tagIn := &awss3.PutBucketTaggingInput{
		Bucket: aws.String(bucket),
		Tagging: &types.Tagging{
			TagSet: []types.Tag{{
				Key:   aws.String("Purpose"),
				Value: aws.String("terraform-state-storage"),
			}},
		},
	}
	if _, err := env.sim.PutBucketTagging(env.ctx, tagIn); err != nil {
		return fmt.Errorf("simulith put tagging: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.PutBucketTagging(env.ctx, tagIn); err != nil {
			return fmt.Errorf("aws put tagging: %w", err)
		}
	}
	simTags, err := env.sim.GetBucketTagging(env.ctx, &awss3.GetBucketTaggingInput{Bucket: aws.String(bucket)})
	if err != nil {
		return fmt.Errorf("simulith get tagging: %w", err)
	}
	if len(simTags.TagSet) == 0 || aws.ToString(simTags.TagSet[0].Value) != "terraform-state-storage" {
		return fmt.Errorf("simulith tags=%v", simTags.TagSet)
	}

	corsIn := &awss3.PutBucketCorsInput{
		Bucket: aws.String(bucket),
		CORSConfiguration: &types.CORSConfiguration{
			CORSRules: []types.CORSRule{{
				AllowedOrigins: []string{"https://example.com"},
				AllowedMethods: []string{"GET", "PUT"},
				AllowedHeaders: []string{"*"},
				MaxAgeSeconds:  aws.Int32(3000),
			}},
		},
	}
	if _, err := env.sim.PutBucketCors(env.ctx, corsIn); err != nil {
		return fmt.Errorf("simulith put cors: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.PutBucketCors(env.ctx, corsIn); err != nil {
			return fmt.Errorf("aws put cors: %w", err)
		}
	}
	simCORS, err := env.sim.GetBucketCors(env.ctx, &awss3.GetBucketCorsInput{Bucket: aws.String(bucket)})
	if err != nil {
		return fmt.Errorf("simulith get cors: %w", err)
	}
	if len(simCORS.CORSRules) == 0 || len(simCORS.CORSRules[0].AllowedOrigins) == 0 ||
		simCORS.CORSRules[0].AllowedOrigins[0] != "https://example.com" {
		return fmt.Errorf("simulith cors=%v", simCORS.CORSRules)
	}

	if _, err := env.sim.DeleteBucketCors(env.ctx, &awss3.DeleteBucketCorsInput{Bucket: aws.String(bucket)}); err != nil {
		return fmt.Errorf("simulith delete cors: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.DeleteBucketCors(env.ctx, &awss3.DeleteBucketCorsInput{Bucket: aws.String(bucket)}); err != nil {
			return fmt.Errorf("aws delete cors: %w", err)
		}
	}
	_, simCORSGone := env.sim.GetBucketCors(env.ctx, &awss3.GetBucketCorsInput{Bucket: aws.String(bucket)})
	if err := requireAPICode(simCORSGone, "NoSuchCORSConfiguration"); err != nil {
		return fmt.Errorf("simulith get cors after delete: %w", err)
	}
	if !env.skipAWS {
		_, awsCORSGone := env.aws.GetBucketCors(env.ctx, &awss3.GetBucketCorsInput{Bucket: aws.String(bucket)})
		if err := requireAPICode(awsCORSGone, "NoSuchCORSConfiguration"); err != nil {
			return fmt.Errorf("aws get cors after delete: %w", err)
		}
	}

	if _, err := env.sim.DeleteBucketTagging(env.ctx, &awss3.DeleteBucketTaggingInput{Bucket: aws.String(bucket)}); err != nil {
		return fmt.Errorf("simulith delete tagging: %w", err)
	}
	if !env.skipAWS {
		if _, err := env.aws.DeleteBucketTagging(env.ctx, &awss3.DeleteBucketTaggingInput{Bucket: aws.String(bucket)}); err != nil {
			return fmt.Errorf("aws delete tagging: %w", err)
		}
	}
	_, simTagsGone := env.sim.GetBucketTagging(env.ctx, &awss3.GetBucketTaggingInput{Bucket: aws.String(bucket)})
	if err := requireAPICode(simTagsGone, "NoSuchTagSet"); err != nil {
		return fmt.Errorf("simulith get tagging after delete: %w", err)
	}
	if !env.skipAWS {
		_, awsTagsGone := env.aws.GetBucketTagging(env.ctx, &awss3.GetBucketTaggingInput{Bucket: aws.String(bucket)})
		if err := requireAPICode(awsTagsGone, "NoSuchTagSet"); err != nil {
			return fmt.Errorf("aws get tagging after delete: %w", err)
		}
	}

	if env.skipAWS {
		_, err := env.sim.DeleteBucket(env.ctx, &awss3.DeleteBucketInput{Bucket: aws.String(bucket)})
		return err
	}
	return deleteBucketBoth(env, bucket)
}

func scenarioMissingBucket(env *env) error {
	bucket := env.bucketName("missing")
	input := &awss3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String("missing.txt"),
	}
	_, simErr := env.sim.GetObject(env.ctx, input)
	if err := requireAPICode(simErr, "NoSuchBucket"); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	_, awsErr := env.aws.GetObject(env.ctx, input)
	if err := requireAPICode(awsErr, "NoSuchBucket"); err != nil {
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

// ── copy, batch delete, multipart ────────────────────────────────────────────

func scenarioCopyDeleteMultipart(env *env) error {
	bucket := env.bucketName("copy-mp")
	defer env.cleanupAWSBucket(bucket)
	defer func() {
		_ = drainBucket(env.ctx, env.sim, bucket)
		_, _ = env.sim.DeleteBucket(env.ctx, &awss3.DeleteBucketInput{Bucket: aws.String(bucket)})
	}()

	if err := createBucketBoth(env, bucket); err != nil {
		return err
	}
	if err := exerciseCopyDeleteMultipart(env.ctx, env.sim, bucket, false); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	if err := exerciseCopyDeleteMultipart(env.ctx, env.aws, bucket, true); err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	return nil
}

func scenarioNotificationsListObjectsV1(env *env) error {
	bucket := env.bucketName("notif-list")
	defer env.cleanupAWSBucket(bucket)

	if err := createBucketBoth(env, bucket); err != nil {
		return err
	}
	fnArn := "arn:aws:lambda:us-east-1:000000000000:function:verify-s3-notify"
	if err := exerciseNotificationsListObjectsV1(env.ctx, env.sim, bucket, fnArn); err != nil {
		return fmt.Errorf("simulith: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	topicArn, deleteTopic, err := env.createAWSNotifyTopic(bucket)
	if err != nil {
		return fmt.Errorf("aws sns topic: %w", err)
	}
	defer deleteTopic()
	if err := exerciseNotificationsListObjectsV1AWS(env.ctx, env.aws, bucket, topicArn); err != nil {
		return fmt.Errorf("aws: %w", err)
	}
	return nil
}

func exerciseNotificationsListObjectsV1AWS(ctx context.Context, client *awss3.Client, bucket, topicArn string) error {
	for _, key := range []string{"a.txt", "b.txt"} {
		if _, err := client.PutObject(ctx, &awss3.PutObjectInput{
			Bucket: aws.String(bucket),
			Key:    aws.String(key),
			Body:   bytes.NewReader([]byte("x")),
		}); err != nil {
			return fmt.Errorf("put %s: %w", key, err)
		}
	}
	if err := assertListObjectsV1MarkerPagination(ctx, client, bucket); err != nil {
		return err
	}
	return assertBucketSNSNotificationRoundTrip(ctx, client, bucket, topicArn)
}

func exerciseNotificationsListObjectsV1(ctx context.Context, client *awss3.Client, bucket, fnArn string) error {
	for _, key := range []string{"a.txt", "b.txt"} {
		if _, err := client.PutObject(ctx, &awss3.PutObjectInput{
			Bucket: aws.String(bucket),
			Key:    aws.String(key),
			Body:   bytes.NewReader([]byte("x")),
		}); err != nil {
			return fmt.Errorf("put %s: %w", key, err)
		}
	}
	if err := assertListObjectsV1MarkerPagination(ctx, client, bucket); err != nil {
		return err
	}
	return assertBucketNotificationRoundTrip(ctx, client, bucket, fnArn)
}

func assertListObjectsV1MarkerPagination(ctx context.Context, client *awss3.Client, bucket string) error {
	first, err := client.ListObjects(ctx, &awss3.ListObjectsInput{
		Bucket:  aws.String(bucket),
		MaxKeys: aws.Int32(1),
	})
	if err != nil {
		return fmt.Errorf("list objects page 1: %w", err)
	}
	if len(first.Contents) != 1 || aws.ToString(first.Contents[0].Key) != "a.txt" {
		return fmt.Errorf("page 1 keys: %v", extractListObjectKeys(first))
	}
	if !aws.ToBool(first.IsTruncated) {
		return fmt.Errorf("page 1: expected IsTruncated true")
	}
	marker := aws.ToString(first.NextMarker)
	if marker == "" && aws.ToBool(first.IsTruncated) && len(first.Contents) > 0 {
		// Real S3 may omit NextMarker; the last key on the page is a valid Marker.
		marker = aws.ToString(first.Contents[len(first.Contents)-1].Key)
	}
	if marker != "a.txt" {
		return fmt.Errorf("page 1 NextMarker=%q want a.txt", marker)
	}

	second, err := client.ListObjects(ctx, &awss3.ListObjectsInput{
		Bucket:  aws.String(bucket),
		MaxKeys: aws.Int32(1),
		Marker:  aws.String(marker),
	})
	if err != nil {
		return fmt.Errorf("list objects page 2: %w", err)
	}
	if len(second.Contents) != 1 || aws.ToString(second.Contents[0].Key) != "b.txt" {
		return fmt.Errorf("page 2 keys: %v", extractListObjectKeys(second))
	}
	if aws.ToString(second.Contents[0].Key) == "a.txt" {
		return fmt.Errorf("page 2 should not include a.txt")
	}
	return nil
}

func extractListObjectKeys(out *awss3.ListObjectsOutput) []string {
	keys := make([]string, 0, len(out.Contents))
	for _, o := range out.Contents {
		keys = append(keys, aws.ToString(o.Key))
	}
	return keys
}

func (env *env) snsClient() (*awssns.Client, error) {
	if env.newSNS != nil {
		return env.newSNS(env.ctx, env.region)
	}
	cfg, err := config.LoadDefaultConfig(env.ctx, config.WithRegion(env.region))
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return awssns.NewFromConfig(cfg), nil
}

func (env *env) createAWSNotifyTopic(bucket string) (topicArn string, cleanup func(), err error) {
	snsClient, err := env.snsClient()
	if err != nil {
		return "", nil, err
	}
	ctx := env.ctx
	name := fmt.Sprintf("simulith-verify-s3-%d", time.Now().UnixNano())
	createOut, err := snsClient.CreateTopic(ctx, &awssns.CreateTopicInput{Name: aws.String(name)})
	if err != nil {
		return "", nil, fmt.Errorf("create topic: %w", err)
	}
	arn := aws.ToString(createOut.TopicArn)
	policy, err := json.Marshal(map[string]any{
		"Version": "2012-10-17",
		"Statement": []map[string]any{{
			"Effect":    "Allow",
			"Principal": map[string]string{"Service": "s3.amazonaws.com"},
			"Action":    "SNS:Publish",
			"Resource":  arn,
			"Condition": map[string]any{
				"ArnLike": map[string]string{"aws:SourceArn": fmt.Sprintf("arn:aws:s3:::%s", bucket)},
			},
		}},
	})
	if err != nil {
		return "", nil, err
	}
	if _, err := snsClient.SetTopicAttributes(ctx, &awssns.SetTopicAttributesInput{
		TopicArn:       aws.String(arn),
		AttributeName:  aws.String("Policy"),
		AttributeValue: aws.String(string(policy)),
	}); err != nil {
		_, _ = snsClient.DeleteTopic(ctx, &awssns.DeleteTopicInput{TopicArn: aws.String(arn)})
		return "", nil, fmt.Errorf("set topic policy: %w", err)
	}
	return arn, func() {
		_, _ = snsClient.DeleteTopic(ctx, &awssns.DeleteTopicInput{TopicArn: aws.String(arn)})
	}, nil
}

func assertBucketSNSNotificationRoundTrip(ctx context.Context, client *awss3.Client, bucket, topicArn string) error {
	putIn := &awss3.PutBucketNotificationConfigurationInput{
		Bucket: aws.String(bucket),
		NotificationConfiguration: &types.NotificationConfiguration{
			TopicConfigurations: []types.TopicConfiguration{{
				Id:       aws.String("verify-cfg"),
				TopicArn: aws.String(topicArn),
				Events:   []types.Event{"s3:ObjectCreated:*"},
			}},
		},
	}
	if _, err := client.PutBucketNotificationConfiguration(ctx, putIn); err != nil {
		return fmt.Errorf("put notification: %w", err)
	}
	got, err := client.GetBucketNotificationConfiguration(ctx, &awss3.GetBucketNotificationConfigurationInput{
		Bucket: aws.String(bucket),
	})
	if err != nil {
		return fmt.Errorf("get notification: %w", err)
	}
	if len(got.TopicConfigurations) != 1 {
		return fmt.Errorf("expected 1 topic config, got %d", len(got.TopicConfigurations))
	}
	cfg := got.TopicConfigurations[0]
	if aws.ToString(cfg.TopicArn) != topicArn {
		return fmt.Errorf("topic arn=%q want %q", aws.ToString(cfg.TopicArn), topicArn)
	}
	if aws.ToString(cfg.Id) != "verify-cfg" {
		return fmt.Errorf("config id=%q", aws.ToString(cfg.Id))
	}
	return nil
}

func assertBucketNotificationRoundTrip(ctx context.Context, client *awss3.Client, bucket, fnArn string) error {
	putIn := &awss3.PutBucketNotificationConfigurationInput{
		Bucket: aws.String(bucket),
		NotificationConfiguration: &types.NotificationConfiguration{
			LambdaFunctionConfigurations: []types.LambdaFunctionConfiguration{{
				Id:                aws.String("verify-cfg"),
				LambdaFunctionArn: aws.String(fnArn),
				Events:            []types.Event{"s3:ObjectCreated:*"},
			}},
		},
	}
	if _, err := client.PutBucketNotificationConfiguration(ctx, putIn); err != nil {
		return fmt.Errorf("put notification: %w", err)
	}
	got, err := client.GetBucketNotificationConfiguration(ctx, &awss3.GetBucketNotificationConfigurationInput{
		Bucket: aws.String(bucket),
	})
	if err != nil {
		return fmt.Errorf("get notification: %w", err)
	}
	if len(got.LambdaFunctionConfigurations) != 1 {
		return fmt.Errorf("expected 1 lambda config, got %d", len(got.LambdaFunctionConfigurations))
	}
	cfg := got.LambdaFunctionConfigurations[0]
	if aws.ToString(cfg.LambdaFunctionArn) != fnArn {
		return fmt.Errorf("lambda arn=%q want %q", aws.ToString(cfg.LambdaFunctionArn), fnArn)
	}
	if aws.ToString(cfg.Id) != "verify-cfg" {
		return fmt.Errorf("config id=%q", aws.ToString(cfg.Id))
	}
	return nil
}

// awsS3MinPartSize is the minimum non-terminal part size for CompleteMultipartUpload on real S3.
const awsS3MinPartSize = 5 * 1024 * 1024

func multipartVerifyParts(realAWS bool) [][]byte {
	if !realAWS {
		return [][]byte{[]byte("aa"), []byte("bb")}
	}
	first := make([]byte, awsS3MinPartSize)
	for i := range first {
		first[i] = 'x'
	}
	return [][]byte{first, []byte("bb")}
}

func exerciseCopyDeleteMultipart(ctx context.Context, client *awss3.Client, bucket string, realAWS bool) error {
	srcKey := "original.txt"
	srcBody := []byte("payload")
	if _, err := client.PutObject(ctx, &awss3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(srcKey),
		Body:   bytes.NewReader(srcBody),
	}); err != nil {
		return fmt.Errorf("put source: %w", err)
	}
	if _, err := client.CopyObject(ctx, &awss3.CopyObjectInput{
		Bucket:     aws.String(bucket),
		Key:        aws.String("copied.txt"),
		CopySource: aws.String(bucket + "/" + srcKey),
	}); err != nil {
		return fmt.Errorf("copy object: %w", err)
	}
	copied, err := objectBody(ctx, client, bucket, "copied.txt")
	if err != nil {
		return fmt.Errorf("get copied object: %w", err)
	}
	if !bytes.Equal(copied, srcBody) {
		return fmt.Errorf("copied body %q != %q", copied, srcBody)
	}

	for _, key := range []string{"one.txt", "two.txt", "keep.txt"} {
		if _, err := client.PutObject(ctx, &awss3.PutObjectInput{
			Bucket: aws.String(bucket),
			Key:    aws.String(key),
			Body:   bytes.NewReader([]byte("x")),
		}); err != nil {
			return fmt.Errorf("put %s: %w", key, err)
		}
	}
	deleted, err := client.DeleteObjects(ctx, &awss3.DeleteObjectsInput{
		Bucket: aws.String(bucket),
		Delete: &types.Delete{
			Objects: []types.ObjectIdentifier{
				{Key: aws.String("one.txt")},
				{Key: aws.String("two.txt")},
			},
		},
	})
	if err != nil {
		return fmt.Errorf("delete objects: %w", err)
	}
	if len(deleted.Errors) > 0 {
		return fmt.Errorf("delete objects error on %s", aws.ToString(deleted.Errors[0].Key))
	}
	if err := objectGone(ctx, client, bucket, "one.txt"); err != nil {
		return err
	}
	if _, err := objectBody(ctx, client, bucket, "keep.txt"); err != nil {
		return fmt.Errorf("kept object: %w", err)
	}

	mpParts := multipartVerifyParts(realAWS)
	if err := completeMultipart(ctx, client, bucket, "large.bin", mpParts); err != nil {
		return err
	}
	got, err := objectBody(ctx, client, bucket, "large.bin")
	if err != nil {
		return fmt.Errorf("get multipart object: %w", err)
	}
	wantBody := bytes.Join(mpParts, nil)
	if !bytes.Equal(got, wantBody) {
		return fmt.Errorf("multipart body len=%d want len=%d", len(got), len(wantBody))
	}

	upload, err := client.CreateMultipartUpload(ctx, &awss3.CreateMultipartUploadInput{
		Bucket: aws.String(bucket),
		Key:    aws.String("aborted.bin"),
	})
	if err != nil {
		return fmt.Errorf("create multipart to abort: %w", err)
	}
	if _, err := client.UploadPart(ctx, &awss3.UploadPartInput{
		Bucket:     aws.String(bucket),
		Key:        aws.String("aborted.bin"),
		UploadId:   upload.UploadId,
		PartNumber: aws.Int32(1),
		Body:       bytes.NewReader([]byte("zz")),
	}); err != nil {
		return fmt.Errorf("upload part to abort: %w", err)
	}
	if _, err := client.AbortMultipartUpload(ctx, &awss3.AbortMultipartUploadInput{
		Bucket:   aws.String(bucket),
		Key:      aws.String("aborted.bin"),
		UploadId: upload.UploadId,
	}); err != nil {
		return fmt.Errorf("abort multipart: %w", err)
	}
	return objectGone(ctx, client, bucket, "aborted.bin")
}

func completeMultipart(ctx context.Context, client *awss3.Client, bucket, key string, parts [][]byte) error {
	upload, err := client.CreateMultipartUpload(ctx, &awss3.CreateMultipartUploadInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("create multipart: %w", err)
	}
	completed := make([]types.CompletedPart, 0, len(parts))
	for i, body := range parts {
		part, err := client.UploadPart(ctx, &awss3.UploadPartInput{
			Bucket:     aws.String(bucket),
			Key:        aws.String(key),
			UploadId:   upload.UploadId,
			PartNumber: aws.Int32(int32(i + 1)),
			Body:       bytes.NewReader(body),
		})
		if err != nil {
			return fmt.Errorf("upload part %d: %w", i+1, err)
		}
		completed = append(completed, types.CompletedPart{
			ETag:       part.ETag,
			PartNumber: aws.Int32(int32(i + 1)),
		})
	}
	if _, err := client.CompleteMultipartUpload(ctx, &awss3.CompleteMultipartUploadInput{
		Bucket:   aws.String(bucket),
		Key:      aws.String(key),
		UploadId: upload.UploadId,
		MultipartUpload: &types.CompletedMultipartUpload{
			Parts: completed,
		},
	}); err != nil {
		return fmt.Errorf("complete multipart: %w", err)
	}
	return nil
}

func objectBody(ctx context.Context, client *awss3.Client, bucket, key string) ([]byte, error) {
	out, err := client.GetObject(ctx, &awss3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, err
	}
	defer out.Body.Close()
	return io.ReadAll(out.Body)
}

func objectGone(ctx context.Context, client *awss3.Client, bucket, key string) error {
	_, err := client.GetObject(ctx, &awss3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err == nil {
		return fmt.Errorf("object %q still exists", key)
	}
	return nil
}

// ── helpers ───────────────────────────────────────────────────────────────────

func createBucketBoth(env *env, bucket string) error {
	simIn := &awss3.CreateBucketInput{Bucket: aws.String(bucket)}
	if _, err := env.sim.CreateBucket(env.ctx, simIn); err != nil {
		return fmt.Errorf("simulith create bucket: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	awsIn := &awss3.CreateBucketInput{Bucket: aws.String(bucket)}
	if env.awsRegion() != "us-east-1" {
		awsIn.CreateBucketConfiguration = &types.CreateBucketConfiguration{
			LocationConstraint: types.BucketLocationConstraint(env.awsRegion()),
		}
	}
	if _, err := env.aws.CreateBucket(env.ctx, awsIn); err != nil {
		return fmt.Errorf("aws create bucket: %w", err)
	}
	env.registerAWSBucket(bucket)
	return nil
}

func putObjectBoth(env *env, bucket, key string, body []byte) error {
	if _, err := env.sim.PutObject(env.ctx, &awss3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		Body:   bytes.NewReader(body),
	}); err != nil {
		return fmt.Errorf("simulith put object %q: %w", key, err)
	}
	if env.skipAWS {
		return nil
	}
	if _, err := env.aws.PutObject(env.ctx, &awss3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		Body:   bytes.NewReader(body),
	}); err != nil {
		return fmt.Errorf("aws put object %q: %w", key, err)
	}
	return nil
}

func deleteBucketBoth(env *env, bucket string) error {
	if _, err := env.sim.DeleteBucket(env.ctx, &awss3.DeleteBucketInput{Bucket: aws.String(bucket)}); err != nil {
		return fmt.Errorf("simulith delete bucket: %w", err)
	}
	if env.skipAWS {
		return nil
	}
	if _, err := env.aws.DeleteBucket(env.ctx, &awss3.DeleteBucketInput{Bucket: aws.String(bucket)}); err != nil {
		return fmt.Errorf("aws delete bucket: %w", err)
	}
	env.untrackAWSBucket(bucket)
	return nil
}

func bucketAlreadyGone(err error) bool {
	var missing *types.NoSuchBucket
	if errors.As(err, &missing) {
		return true
	}
	var apiErr smithy.APIError
	return err != nil && errors.As(err, &apiErr) && apiErr.ErrorCode() == "NoSuchBucket"
}

func (env *env) cleanupAWSBucket(name string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil {
		return
	}
	// Drain objects first (DeleteBucket requires empty bucket on real AWS).
	_ = drainBucket(env.ctx, env.aws, name)
	if _, err := env.aws.DeleteBucket(env.ctx, &awss3.DeleteBucketInput{Bucket: aws.String(name)}); err != nil {
		if bucketAlreadyGone(err) {
			env.untrackAWSBucket(name)
			return
		}
		fmt.Fprintf(env.output, "  warn: could not delete AWS bucket %q: %v\n", name, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, name)
		}
		return
	}
	env.untrackAWSBucket(name)
}

// drainBucket removes all objects so the bucket can be deleted on real AWS.
func drainBucket(ctx context.Context, client *awss3.Client, bucket string) error {
	paginator := awss3.NewListObjectsV2Paginator(client, &awss3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return err
		}
		for _, obj := range page.Contents {
			if _, err := client.DeleteObject(ctx, &awss3.DeleteObjectInput{
				Bucket: aws.String(bucket),
				Key:    obj.Key,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func bucketInList(buckets []types.Bucket, name string) bool {
	for _, b := range buckets {
		if aws.ToString(b.Name) == name {
			return true
		}
	}
	return false
}

func (env *env) awsRegion() string {
	// Region is embedded in bucketPrefix for name uniqueness; extract from client config if needed.
	// Fallback: us-east-1.
	return "us-east-1"
}

func compareListOutputs(awsOut, simOut *awss3.ListObjectsV2Output) error {
	awsKeys := extractKeys(awsOut)
	simKeys := extractKeys(simOut)

	awsJSON, err := compare.MarshalOutput(awsKeys)
	if err != nil {
		return fmt.Errorf("marshal aws keys: %w", err)
	}
	simJSON, err := compare.MarshalOutput(simKeys)
	if err != nil {
		return fmt.Errorf("marshal simulith keys: %w", err)
	}
	na, err := compare.NormalizeS3(awsJSON)
	if err != nil {
		return fmt.Errorf("normalize aws: %w", err)
	}
	nb, err := compare.NormalizeS3(simJSON)
	if err != nil {
		return fmt.Errorf("normalize simulith: %w", err)
	}
	ok, diff, detail := compare.EqualS3WithDetail(na, nb)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}

func extractKeys(out *awss3.ListObjectsV2Output) []string {
	keys := make([]string, 0, len(out.Contents))
	for _, obj := range out.Contents {
		keys = append(keys, strings.TrimSpace(aws.ToString(obj.Key)))
	}
	return keys
}

// AllScenarios returns scenario names (used in tests to validate counts).
func AllScenarios() []string {
	names := make([]string, len(allScenarios))
	for i, sc := range allScenarios {
		names[i] = sc.name
	}
	return names
}
