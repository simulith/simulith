package cloudfront

import (
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscloudfront "github.com/aws/aws-sdk-go-v2/service/cloudfront"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront/types"
	"github.com/simulith/simulith/runtime/internal/verify/compare"
)

type scenario struct {
	name string
	run  func(*env) error
}

const managedCachingOptimizedID = "658327ea-f89d-4fab-a63d-7e88639e58f6"

var allScenarios = []scenario{
	{name: "oac-create-get", run: scenarioOACCreateGet},
	{name: "distribution-oac-lifecycle", run: scenarioDistributionOACLifecycle},
	{name: "distribution-config-update-delete", run: scenarioDistributionConfigUpdateDelete},
	{name: "managed-cache-policies", run: scenarioManagedCachePolicies},
	{name: "distribution-tags", run: scenarioDistributionTags},
}

func createOACInput(name string) *awscloudfront.CreateOriginAccessControlInput {
	return &awscloudfront.CreateOriginAccessControlInput{
		OriginAccessControlConfig: &types.OriginAccessControlConfig{
			Name:                          aws.String(name),
			Description:                   aws.String("simulith verify"),
			OriginAccessControlOriginType: types.OriginAccessControlOriginTypesS3,
			SigningBehavior:               types.OriginAccessControlSigningBehaviorsAlways,
			SigningProtocol:               types.OriginAccessControlSigningProtocolsSigv4,
		},
	}
}

func createDistributionInput(oacID, originDomain, callerRef string) *awscloudfront.CreateDistributionInput {
	originID := "s3-origin"
	return &awscloudfront.CreateDistributionInput{
		DistributionConfig: &types.DistributionConfig{
			CallerReference:   aws.String(callerRef),
			Comment:           aws.String("simulith verify"),
			Enabled:           aws.Bool(true),
			DefaultRootObject: aws.String("index.html"),
			Origins: &types.Origins{
				Quantity: aws.Int32(1),
				Items: []types.Origin{
					{
						Id:                    aws.String(originID),
						DomainName:            aws.String(originDomain),
						OriginAccessControlId: aws.String(oacID),
					},
				},
			},
			DefaultCacheBehavior: &types.DefaultCacheBehavior{
				TargetOriginId:       aws.String(originID),
				ViewerProtocolPolicy: types.ViewerProtocolPolicyRedirectToHttps,
				AllowedMethods: &types.AllowedMethods{
					Quantity: aws.Int32(3),
					Items:    []types.Method{types.MethodGet, types.MethodHead, types.MethodOptions},
					CachedMethods: &types.CachedMethods{
						Quantity: aws.Int32(2),
						Items:    []types.Method{types.MethodGet, types.MethodHead},
					},
				},
				Compress: aws.Bool(true),
				ForwardedValues: &types.ForwardedValues{
					QueryString: aws.Bool(false),
					Cookies:     &types.CookiePreference{Forward: types.ItemSelectionNone},
				},
			},
			ViewerCertificate: &types.ViewerCertificate{
				CloudFrontDefaultCertificate: aws.Bool(true),
			},
		},
	}
}

func scenarioOACCreateGet(env *env) error {
	name := env.resourceName("oac")
	createIn := createOACInput(name)
	defer env.cleanupAWSOAC("")

	simCreate, err := env.sim.CreateOriginAccessControl(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("simulith create origin access control: %w", err)
	}
	simID := aws.ToString(simCreate.OriginAccessControl.Id)
	if simID == "" {
		return fmt.Errorf("simulith: missing OAC id")
	}

	simGet, err := env.sim.GetOriginAccessControl(env.ctx, &awscloudfront.GetOriginAccessControlInput{
		Id: aws.String(simID),
	})
	if err != nil {
		return fmt.Errorf("simulith get origin access control: %w", err)
	}
	if got := aws.ToString(simGet.OriginAccessControl.OriginAccessControlConfig.Name); got != name {
		return fmt.Errorf("simulith get OAC: name %q != %q", got, name)
	}

	if env.skipAWS {
		return nil
	}

	awsCreate, err := env.aws.CreateOriginAccessControl(env.ctx, createIn)
	if err != nil {
		return fmt.Errorf("aws create origin access control: %w", err)
	}
	awsID := aws.ToString(awsCreate.OriginAccessControl.Id)
	if awsID == "" {
		return fmt.Errorf("aws: missing OAC id")
	}
	env.registerAWSOAC(awsID)

	if err := compareOutputs(awsCreate, simCreate); err != nil {
		return err
	}

	awsGet, err := env.aws.GetOriginAccessControl(env.ctx, &awscloudfront.GetOriginAccessControlInput{
		Id: aws.String(awsID),
	})
	if err != nil {
		return fmt.Errorf("aws get origin access control: %w", err)
	}
	if err := compareOutputs(awsGet, simGet); err != nil {
		return err
	}

	if err := cleanupAWSOAC(env, awsID); err != nil {
		return err
	}
	env.untrackAWSOAC(awsID)
	return nil
}

func scenarioDistributionOACLifecycle(env *env) error {
	oacName := env.resourceName("dist-oac")
	callerRef := env.resourceName("dist")
	originDomain := "simulith-verify-bucket.s3.amazonaws.com"

	oacCreate, err := env.sim.CreateOriginAccessControl(env.ctx, createOACInput(oacName))
	if err != nil {
		return fmt.Errorf("simulith create OAC: %w", err)
	}
	oacID := aws.ToString(oacCreate.OriginAccessControl.Id)
	if oacID == "" {
		return fmt.Errorf("simulith: missing OAC id")
	}

	distIn := createDistributionInput(oacID, originDomain, callerRef)
	simCreate, err := env.sim.CreateDistribution(env.ctx, distIn)
	if err != nil {
		return fmt.Errorf("simulith create distribution: %w", err)
	}
	distID := aws.ToString(simCreate.Distribution.Id)
	if distID == "" {
		return fmt.Errorf("simulith: missing distribution id")
	}
	if got := aws.ToString(simCreate.Distribution.Status); got != "Deployed" {
		return fmt.Errorf("simulith create distribution: expected Deployed, got %s", got)
	}
	if aws.ToString(simCreate.Distribution.DomainName) == "" {
		return fmt.Errorf("simulith create distribution: missing domain name")
	}

	simGet, err := env.sim.GetDistribution(env.ctx, &awscloudfront.GetDistributionInput{
		Id: aws.String(distID),
	})
	if err != nil {
		return fmt.Errorf("simulith get distribution: %w", err)
	}
	if aws.ToString(simGet.Distribution.Id) != distID {
		return fmt.Errorf("simulith get distribution: id mismatch")
	}

	simList, err := env.sim.ListDistributions(env.ctx, &awscloudfront.ListDistributionsInput{})
	if err != nil {
		return fmt.Errorf("simulith list distributions: %w", err)
	}
	if !distributionInList(simList.DistributionList, distID) {
		return fmt.Errorf("simulith: distribution %q not found in ListDistributions", distID)
	}

	// Distribution AWS parity is out of scope (deploy latency); OAC parity covered in oac-create-get.
	return nil
}

func scenarioDistributionConfigUpdateDelete(env *env) error {
	oacName := env.resourceName("cfg-oac")
	callerRef := env.resourceName("cfg-dist")
	originDomain := "simulith-verify-bucket.s3.amazonaws.com"

	oacCreate, err := env.sim.CreateOriginAccessControl(env.ctx, createOACInput(oacName))
	if err != nil {
		return fmt.Errorf("simulith create OAC: %w", err)
	}
	oacID := aws.ToString(oacCreate.OriginAccessControl.Id)
	if oacID == "" {
		return fmt.Errorf("simulith: missing OAC id")
	}

	distIn := createDistributionInput(oacID, originDomain, callerRef)
	simCreate, err := env.sim.CreateDistribution(env.ctx, distIn)
	if err != nil {
		return fmt.Errorf("simulith create distribution: %w", err)
	}
	distID := aws.ToString(simCreate.Distribution.Id)
	if distID == "" {
		return fmt.Errorf("simulith: missing distribution id")
	}

	simConfig, err := env.sim.GetDistributionConfig(env.ctx, &awscloudfront.GetDistributionConfigInput{
		Id: aws.String(distID),
	})
	if err != nil {
		return fmt.Errorf("simulith get distribution config: %w", err)
	}
	configETag := aws.ToString(simConfig.ETag)
	if configETag == "" {
		return fmt.Errorf("simulith get distribution config: missing ETag")
	}
	if simConfig.DistributionConfig == nil {
		return fmt.Errorf("simulith get distribution config: missing config")
	}
	if !aws.ToBool(simConfig.DistributionConfig.Enabled) {
		return fmt.Errorf("simulith get distribution config: expected enabled distribution")
	}

	updatedComment := "simulith verify updated"
	cfg := *simConfig.DistributionConfig
	cfg.Comment = aws.String(updatedComment)
	cfg.Enabled = aws.Bool(false)

	simUpdate, err := env.sim.UpdateDistribution(env.ctx, &awscloudfront.UpdateDistributionInput{
		Id:                 aws.String(distID),
		IfMatch:            aws.String(configETag),
		DistributionConfig: &cfg,
	})
	if err != nil {
		return fmt.Errorf("simulith update distribution: %w", err)
	}
	updateETag := aws.ToString(simUpdate.ETag)
	if updateETag == "" {
		return fmt.Errorf("simulith update distribution: missing ETag")
	}
	if got := aws.ToString(simUpdate.Distribution.DistributionConfig.Comment); got != updatedComment {
		return fmt.Errorf("simulith update distribution: comment %q != %q", got, updatedComment)
	}
	if aws.ToBool(simUpdate.Distribution.DistributionConfig.Enabled) {
		return fmt.Errorf("simulith update distribution: expected disabled distribution")
	}

	_, err = env.sim.DeleteDistribution(env.ctx, &awscloudfront.DeleteDistributionInput{
		Id:      aws.String(distID),
		IfMatch: aws.String(updateETag),
	})
	if err != nil {
		return fmt.Errorf("simulith delete distribution: %w", err)
	}

	oacGet, err := env.sim.GetOriginAccessControl(env.ctx, &awscloudfront.GetOriginAccessControlInput{
		Id: aws.String(oacID),
	})
	if err != nil {
		return fmt.Errorf("simulith get OAC before delete: %w", err)
	}
	_, err = env.sim.DeleteOriginAccessControl(env.ctx, &awscloudfront.DeleteOriginAccessControlInput{
		Id:      aws.String(oacID),
		IfMatch: oacGet.ETag,
	})
	if err != nil {
		return fmt.Errorf("simulith delete origin access control: %w", err)
	}

	// Distribution lifecycle AWS parity is out of scope (deploy latency).
	return nil
}

func scenarioDistributionTags(env *env) error {
	oacName := env.resourceName("tag-oac")
	callerRef := env.resourceName("tag-dist")
	originDomain := "simulith-verify-bucket.s3.amazonaws.com"

	var oacID, distID string
	defer func() {
		if distID != "" {
			if got, err := env.sim.GetDistribution(env.ctx, &awscloudfront.GetDistributionInput{Id: aws.String(distID)}); err == nil {
				_, _ = env.sim.DeleteDistribution(env.ctx, &awscloudfront.DeleteDistributionInput{
					Id:      aws.String(distID),
					IfMatch: got.ETag,
				})
			}
		}
		if oacID != "" {
			if got, err := env.sim.GetOriginAccessControl(env.ctx, &awscloudfront.GetOriginAccessControlInput{Id: aws.String(oacID)}); err == nil {
				_, _ = env.sim.DeleteOriginAccessControl(env.ctx, &awscloudfront.DeleteOriginAccessControlInput{
					Id:      aws.String(oacID),
					IfMatch: got.ETag,
				})
			}
		}
	}()

	oacCreate, err := env.sim.CreateOriginAccessControl(env.ctx, createOACInput(oacName))
	if err != nil {
		return fmt.Errorf("simulith create OAC: %w", err)
	}
	oacID = aws.ToString(oacCreate.OriginAccessControl.Id)
	if oacID == "" {
		return fmt.Errorf("simulith: missing OAC id")
	}

	simCreate, err := env.sim.CreateDistribution(env.ctx, createDistributionInput(oacID, originDomain, callerRef))
	if err != nil {
		return fmt.Errorf("simulith create distribution: %w", err)
	}
	distID = aws.ToString(simCreate.Distribution.Id)
	if distID == "" {
		return fmt.Errorf("simulith: missing distribution id")
	}

	const tagKey = "ManagedBy"
	const tagValue = "terraform"
	resource := fmt.Sprintf("arn:aws:cloudfront::000000000000:distribution/%s", distID)
	if _, err := env.sim.TagResource(env.ctx, &awscloudfront.TagResourceInput{
		Resource: aws.String(resource),
		Tags: &types.Tags{
			Items: []types.Tag{{Key: aws.String(tagKey), Value: aws.String(tagValue)}},
		},
	}); err != nil {
		return fmt.Errorf("simulith tag resource: %w", err)
	}

	listed, err := env.sim.ListTagsForResource(env.ctx, &awscloudfront.ListTagsForResourceInput{
		Resource: aws.String(resource),
	})
	if err != nil {
		return fmt.Errorf("simulith list tags for resource: %w", err)
	}
	if !tagValueIs(listed.Tags, tagKey, tagValue) {
		return fmt.Errorf("simulith: tag %s=%s not listed", tagKey, tagValue)
	}

	if got, err := env.sim.GetDistribution(env.ctx, &awscloudfront.GetDistributionInput{Id: aws.String(distID)}); err != nil {
		return fmt.Errorf("simulith get distribution before delete: %w", err)
	} else if _, err := env.sim.DeleteDistribution(env.ctx, &awscloudfront.DeleteDistributionInput{
		Id:      aws.String(distID),
		IfMatch: got.ETag,
	}); err != nil {
		return fmt.Errorf("simulith delete distribution: %w", err)
	}
	distID = ""

	oacGet, err := env.sim.GetOriginAccessControl(env.ctx, &awscloudfront.GetOriginAccessControlInput{Id: aws.String(oacID)})
	if err != nil {
		return fmt.Errorf("simulith get OAC before delete: %w", err)
	}
	if _, err := env.sim.DeleteOriginAccessControl(env.ctx, &awscloudfront.DeleteOriginAccessControlInput{
		Id:      aws.String(oacID),
		IfMatch: oacGet.ETag,
	}); err != nil {
		return fmt.Errorf("simulith delete origin access control: %w", err)
	}
	oacID = ""
	return nil
}

func tagValueIs(tags *types.Tags, key, value string) bool {
	if tags == nil {
		return false
	}
	for _, tag := range tags.Items {
		if aws.ToString(tag.Key) == key && aws.ToString(tag.Value) == value {
			return true
		}
	}
	return false
}

func scenarioManagedCachePolicies(env *env) error {
	simList, err := env.sim.ListCachePolicies(env.ctx, &awscloudfront.ListCachePoliciesInput{})
	if err != nil {
		return fmt.Errorf("simulith list cache policies: %w", err)
	}
	if !cachePolicyInList(simList.CachePolicyList, managedCachingOptimizedID) {
		return fmt.Errorf("simulith list cache policies: missing managed policy %q", managedCachingOptimizedID)
	}

	simGet, err := env.sim.GetCachePolicy(env.ctx, &awscloudfront.GetCachePolicyInput{
		Id: aws.String(managedCachingOptimizedID),
	})
	if err != nil {
		return fmt.Errorf("simulith get cache policy: %w", err)
	}
	if got := aws.ToString(simGet.CachePolicy.CachePolicyConfig.Name); got != "Managed-CachingOptimized" {
		return fmt.Errorf("simulith get cache policy: name %q != Managed-CachingOptimized", got)
	}

	if env.skipAWS {
		return nil
	}

	awsList, err := env.aws.ListCachePolicies(env.ctx, &awscloudfront.ListCachePoliciesInput{})
	if err != nil {
		return fmt.Errorf("aws list cache policies: %w", err)
	}
	if !cachePolicyInList(awsList.CachePolicyList, managedCachingOptimizedID) {
		return fmt.Errorf("aws list cache policies: missing managed policy %q", managedCachingOptimizedID)
	}
	if err := compareOutputs(awsList, simList); err != nil {
		return err
	}

	awsGet, err := env.aws.GetCachePolicy(env.ctx, &awscloudfront.GetCachePolicyInput{
		Id: aws.String(managedCachingOptimizedID),
	})
	if err != nil {
		return fmt.Errorf("aws get cache policy: %w", err)
	}
	return compareOutputs(awsGet, simGet)
}

func cachePolicyInList(list *types.CachePolicyList, id string) bool {
	if list == nil {
		return false
	}
	for _, item := range list.Items {
		if item.CachePolicy == nil {
			continue
		}
		if aws.ToString(item.CachePolicy.Id) == id {
			return true
		}
	}
	return false
}

func distributionInList(list *types.DistributionList, id string) bool {
	if list == nil {
		return false
	}
	for _, item := range list.Items {
		if aws.ToString(item.Id) == id {
			return true
		}
	}
	return false
}

func (env *env) cleanupAWSOAC(id string) {
	if env.skipAWS || env.skipAWSCleanup || env.aws == nil {
		return
	}
	if id == "" && len(env.awsOACs) > 0 {
		id = env.awsOACs[len(env.awsOACs)-1]
	}
	if id == "" {
		return
	}
	if err := cleanupAWSOAC(env, id); err != nil {
		fmt.Fprintf(env.output, "  warn: could not delete AWS CloudFront OAC %q: %v\n", id, err)
		if env.strictCleanup {
			env.cleanupFailed = append(env.cleanupFailed, id)
		}
		return
	}
	env.untrackAWSOAC(id)
}

func cleanupAWSOAC(env *env, id string) error {
	if env.skipAWS || env.aws == nil || id == "" {
		return nil
	}
	getOut, err := env.aws.GetOriginAccessControl(env.ctx, &awscloudfront.GetOriginAccessControlInput{
		Id: aws.String(id),
	})
	if err != nil {
		var notFound *types.NoSuchOriginAccessControl
		if errors.As(err, &notFound) {
			return nil
		}
		return err
	}
	_, err = env.aws.DeleteOriginAccessControl(env.ctx, &awscloudfront.DeleteOriginAccessControlInput{
		Id:      aws.String(id),
		IfMatch: getOut.ETag,
	})
	if err != nil {
		var notFound *types.NoSuchOriginAccessControl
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
	ok, diff, detail := compare.EqualCloudFrontWithDetail(awsJSON, simJSON)
	if !ok {
		return newDiffError(diff, detail)
	}
	return nil
}
