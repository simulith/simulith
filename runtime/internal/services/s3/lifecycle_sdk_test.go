package s3

import (
	"context"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/simulith/simulith/runtime/internal/config"
)

func TestHandler_lifecycleSDKSeesRules(t *testing.T) {
	t.Parallel()
	store := openTestStore(t)
	h := NewHandler(nil, config.Auth{ValidateSignatures: false}, store)
	if err := h.EnsureLayout(t.Context()); err != nil {
		t.Fatalf("EnsureLayout: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	cfg, err := awsconfig.LoadDefaultConfig(context.Background(),
		awsconfig.WithRegion("us-east-1"),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider("test", "secret", "")),
	)
	if err != nil {
		t.Fatalf("aws config: %v", err)
	}
	client := awss3.NewFromConfig(cfg, func(o *awss3.Options) {
		o.BaseEndpoint = aws.String(srv.URL)
		o.UsePathStyle = true
	})
	if _, err := client.CreateBucket(context.Background(), &awss3.CreateBucketInput{
		Bucket: aws.String("sdk-life-bucket"),
	}); err != nil {
		t.Fatalf("create bucket: %v", err)
	}

	// Same shape as terraform-provider-aws v5 Expand for terraform-state-min:
	// null filter → empty LifecycleRuleFilter; TDMOS default all_storage_classes_128K.
	rules := []types.LifecycleRule{{
		ID:     aws.String("cleanup-old-versions"),
		Status: types.ExpirationStatusEnabled,
		Filter: &types.LifecycleRuleFilter{},
		NoncurrentVersionExpiration: &types.NoncurrentVersionExpiration{
			NoncurrentDays: aws.Int32(90),
		},
		AbortIncompleteMultipartUpload: &types.AbortIncompleteMultipartUpload{
			DaysAfterInitiation: aws.Int32(7),
		},
	}}
	tdmos := types.TransitionDefaultMinimumObjectSizeAllStorageClasses128k
	if _, err := client.PutBucketLifecycleConfiguration(context.Background(), &awss3.PutBucketLifecycleConfigurationInput{
		Bucket:                             aws.String("sdk-life-bucket"),
		TransitionDefaultMinimumObjectSize: tdmos,
		LifecycleConfiguration:             &types.BucketLifecycleConfiguration{Rules: rules},
	}); err != nil {
		t.Fatalf("sdk put lifecycle: %v", err)
	}

	out, err := client.GetBucketLifecycleConfiguration(context.Background(), &awss3.GetBucketLifecycleConfigurationInput{
		Bucket: aws.String("sdk-life-bucket"),
	})
	if err != nil {
		t.Fatalf("sdk get lifecycle: %v", err)
	}
	if out.TransitionDefaultMinimumObjectSize != tdmos {
		t.Fatalf("tdmos=%q want %q", out.TransitionDefaultMinimumObjectSize, tdmos)
	}
	if !reflect.DeepEqual(out.Rules, rules) {
		t.Fatalf("provider waiter DeepEqual failed\nput=%#v\nget=%#v", rules, out.Rules)
	}
}
