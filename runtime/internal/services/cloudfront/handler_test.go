package cloudfront

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awscloudfront "github.com/aws/aws-sdk-go-v2/service/cloudfront"
	"github.com/aws/aws-sdk-go-v2/service/cloudfront/types"
	"github.com/simulith/simulith/runtime/internal/config"
	"github.com/simulith/simulith/runtime/internal/protocol"
	"github.com/simulith/simulith/runtime/internal/services/s3"
	"github.com/simulith/simulith/runtime/internal/state"
)

func testHandler(t *testing.T) *Handler {
	t.Helper()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return NewHandler(store, store, "us-east-1", "123456789012")
}

func TestCloudFront_createOACAndDistribution(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	createOACReq := httptest.NewRequest(http.MethodPost, cfOACPrefix, strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<OriginAccessControlConfig xmlns="http://cloudfront.amazonaws.com/doc/2020-05-31/">
  <Name>demo-web-oac</Name>
  <Description>demo OAC</Description>
  <OriginAccessControlOriginType>s3</OriginAccessControlOriginType>
  <SigningBehavior>always</SigningBehavior>
  <SigningProtocol>sigv4</SigningProtocol>
</OriginAccessControlConfig>`))
	createOACReq.Header.Set("Content-Type", "text/xml")
	createOACRec := httptest.NewRecorder()
	h.ServeREST(createOACRec, createOACReq)
	if createOACRec.Code != http.StatusCreated {
		t.Fatalf("create OAC status=%d body=%s", createOACRec.Code, createOACRec.Body.String())
	}
	oacID := extractXMLTag(createOACRec.Body.String(), "Id")
	if oacID == "" || !strings.HasPrefix(oacID, "E") {
		t.Fatalf("unexpected OAC id: %q body=%s", oacID, createOACRec.Body.String())
	}

	getOACReq := httptest.NewRequest(http.MethodGet, cfOACPrefix+"/"+oacID, nil)
	getOACRec := httptest.NewRecorder()
	h.ServeREST(getOACRec, getOACReq)
	if getOACRec.Code != http.StatusOK {
		t.Fatalf("get OAC status=%d body=%s", getOACRec.Code, getOACRec.Body.String())
	}
	if !strings.Contains(getOACRec.Body.String(), "demo-web-oac") {
		t.Fatalf("unexpected get OAC body: %s", getOACRec.Body.String())
	}

	createDistReq := httptest.NewRequest(http.MethodPost, cfDistPrefix, strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<DistributionConfig xmlns="http://cloudfront.amazonaws.com/doc/2020-05-31/">
  <CallerReference>demo-cf-dist</CallerReference>
  <Comment>demo distribution</Comment>
  <DefaultRootObject>index.html</DefaultRootObject>
  <Enabled>true</Enabled>
  <Origins>
    <Quantity>1</Quantity>
    <Items>
      <Origin>
        <Id>s3-web</Id>
        <DomainName>demo-bucket.s3.amazonaws.com</DomainName>
        <OriginAccessControlId>`+oacID+`</OriginAccessControlId>
      </Origin>
    </Items>
  </Origins>
  <DefaultCacheBehavior>
    <TargetOriginId>s3-web</TargetOriginId>
    <ViewerProtocolPolicy>redirect-to-https</ViewerProtocolPolicy>
    <AllowedMethods><Quantity>3</Quantity><Items><Method>GET</Method><Method>HEAD</Method><Method>OPTIONS</Method></Items></AllowedMethods>
    <Compress>true</Compress>
  </DefaultCacheBehavior>
  <ViewerCertificate><CloudFrontDefaultCertificate>true</CloudFrontDefaultCertificate></ViewerCertificate>
</DistributionConfig>`))
	createDistReq.Header.Set("Content-Type", "text/xml")
	createDistRec := httptest.NewRecorder()
	h.ServeREST(createDistRec, createDistReq)
	if createDistRec.Code != http.StatusCreated {
		t.Fatalf("create distribution status=%d body=%s", createDistRec.Code, createDistRec.Body.String())
	}
	distID := extractXMLTag(createDistRec.Body.String(), "Id")
	if distID == "" {
		t.Fatalf("missing distribution id: %s", createDistRec.Body.String())
	}
	if !strings.Contains(createDistRec.Body.String(), "Deployed") {
		t.Fatalf("expected Deployed status: %s", createDistRec.Body.String())
	}
	if !strings.Contains(createDistRec.Body.String(), ".cloudfront.net") {
		t.Fatalf("expected cloudfront domain: %s", createDistRec.Body.String())
	}

	getDistReq := httptest.NewRequest(http.MethodGet, cfDistPrefix+"/"+distID, nil)
	getDistRec := httptest.NewRecorder()
	h.ServeREST(getDistRec, getDistReq)
	if getDistRec.Code != http.StatusOK {
		t.Fatalf("get distribution status=%d body=%s", getDistRec.Code, getDistRec.Body.String())
	}
	if getDistRec.Header().Get("ETag") == "" {
		t.Fatalf("expected ETag header on GetDistribution")
	}
	if !strings.Contains(getDistRec.Body.String(), "s3-web") {
		t.Fatalf("unexpected get distribution body: %s", getDistRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, cfDistPrefix, nil)
	listRec := httptest.NewRecorder()
	h.ServeREST(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list distributions status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), distID) {
		t.Fatalf("list missing distribution id: %s", listRec.Body.String())
	}
}

func TestCloudFront_updateAndDeleteDistribution(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	oacID := createTestOAC(t, h)
	distID, etag := createTestDistribution(t, h, oacID)

	getConfigReq := httptest.NewRequest(http.MethodGet, cfDistPrefix+"/"+distID+"/config", nil)
	getConfigRec := httptest.NewRecorder()
	h.ServeREST(getConfigRec, getConfigReq)
	if getConfigRec.Code != http.StatusOK {
		t.Fatalf("get distribution config status=%d body=%s", getConfigRec.Code, getConfigRec.Body.String())
	}
	if getConfigRec.Header().Get("ETag") != etag {
		t.Fatalf("expected config ETag %q, got %q", etag, getConfigRec.Header().Get("ETag"))
	}

	updateReq := httptest.NewRequest(http.MethodPut, cfDistPrefix+"/"+distID+"/config", strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<DistributionConfig xmlns="http://cloudfront.amazonaws.com/doc/2020-05-31/">
  <CallerReference>demo-cf-dist</CallerReference>
  <Comment>updated distribution</Comment>
  <DefaultRootObject>index.html</DefaultRootObject>
  <Enabled>false</Enabled>
  <Origins>
    <Quantity>1</Quantity>
    <Items>
      <Origin>
        <Id>s3-web</Id>
        <DomainName>demo-bucket.s3.amazonaws.com</DomainName>
        <OriginAccessControlId>`+oacID+`</OriginAccessControlId>
      </Origin>
    </Items>
  </Origins>
  <DefaultCacheBehavior>
    <TargetOriginId>s3-web</TargetOriginId>
    <ViewerProtocolPolicy>redirect-to-https</ViewerProtocolPolicy>
  </DefaultCacheBehavior>
  <ViewerCertificate><CloudFrontDefaultCertificate>true</CloudFrontDefaultCertificate></ViewerCertificate>
</DistributionConfig>`))
	updateReq.Header.Set("Content-Type", "text/xml")
	updateReq.Header.Set("If-Match", etag)
	updateRec := httptest.NewRecorder()
	h.ServeREST(updateRec, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("update distribution status=%d body=%s", updateRec.Code, updateRec.Body.String())
	}
	newETag := updateRec.Header().Get("ETag")
	if newETag == "" || newETag == etag {
		t.Fatalf("expected new ETag after update, got %q", newETag)
	}
	if !strings.Contains(updateRec.Body.String(), "updated distribution") {
		t.Fatalf("unexpected update body: %s", updateRec.Body.String())
	}

	delDistReq := httptest.NewRequest(http.MethodDelete, cfDistPrefix+"/"+distID, nil)
	delDistReq.Header.Set("If-Match", newETag)
	delDistRec := httptest.NewRecorder()
	h.ServeREST(delDistRec, delDistReq)
	if delDistRec.Code != http.StatusOK {
		t.Fatalf("delete distribution status=%d body=%s", delDistRec.Code, delDistRec.Body.String())
	}

	delOACReq := httptest.NewRequest(http.MethodDelete, cfOACPrefix+"/"+oacID, nil)
	delOACRec := httptest.NewRecorder()
	h.ServeREST(delOACRec, delOACReq)
	if delOACRec.Code != http.StatusOK {
		t.Fatalf("delete OAC status=%d body=%s", delOACRec.Code, delOACRec.Body.String())
	}
}

func createTestOAC(t *testing.T, h *Handler) string {
	t.Helper()
	createOACReq := httptest.NewRequest(http.MethodPost, cfOACPrefix, strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<OriginAccessControlConfig xmlns="http://cloudfront.amazonaws.com/doc/2020-05-31/">
  <Name>demo-web-oac</Name>
  <OriginAccessControlOriginType>s3</OriginAccessControlOriginType>
  <SigningBehavior>always</SigningBehavior>
  <SigningProtocol>sigv4</SigningProtocol>
</OriginAccessControlConfig>`))
	createOACReq.Header.Set("Content-Type", "text/xml")
	createOACRec := httptest.NewRecorder()
	h.ServeREST(createOACRec, createOACReq)
	if createOACRec.Code != http.StatusCreated {
		t.Fatalf("create OAC status=%d body=%s", createOACRec.Code, createOACRec.Body.String())
	}
	oacID := extractXMLTag(createOACRec.Body.String(), "Id")
	if oacID == "" {
		t.Fatalf("missing OAC id")
	}
	return oacID
}

func createTestDistribution(t *testing.T, h *Handler, oacID string) (string, string) {
	t.Helper()
	createDistReq := httptest.NewRequest(http.MethodPost, cfDistPrefix, strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<DistributionConfig xmlns="http://cloudfront.amazonaws.com/doc/2020-05-31/">
  <CallerReference>demo-cf-dist</CallerReference>
  <Comment>demo distribution</Comment>
  <DefaultRootObject>index.html</DefaultRootObject>
  <Enabled>true</Enabled>
  <Origins>
    <Quantity>1</Quantity>
    <Items>
      <Origin>
        <Id>s3-web</Id>
        <DomainName>demo-bucket.s3.amazonaws.com</DomainName>
        <OriginAccessControlId>`+oacID+`</OriginAccessControlId>
      </Origin>
    </Items>
  </Origins>
  <DefaultCacheBehavior>
    <TargetOriginId>s3-web</TargetOriginId>
    <ViewerProtocolPolicy>redirect-to-https</ViewerProtocolPolicy>
  </DefaultCacheBehavior>
  <ViewerCertificate><CloudFrontDefaultCertificate>true</CloudFrontDefaultCertificate></ViewerCertificate>
</DistributionConfig>`))
	createDistReq.Header.Set("Content-Type", "text/xml")
	createDistRec := httptest.NewRecorder()
	h.ServeREST(createDistRec, createDistReq)
	if createDistRec.Code != http.StatusCreated {
		t.Fatalf("create distribution status=%d body=%s", createDistRec.Code, createDistRec.Body.String())
	}
	distID := extractXMLTag(createDistRec.Body.String(), "Id")
	getDistReq := httptest.NewRequest(http.MethodGet, cfDistPrefix+"/"+distID, nil)
	getDistRec := httptest.NewRecorder()
	h.ServeREST(getDistRec, getDistReq)
	if getDistRec.Code != http.StatusOK {
		t.Fatalf("get distribution status=%d body=%s", getDistRec.Code, getDistRec.Body.String())
	}
	etag := getDistRec.Header().Get("ETag")
	if etag == "" {
		t.Fatalf("missing ETag on get distribution")
	}
	if !strings.Contains(getDistRec.Body.String(), "HostedZoneId") {
		t.Fatalf("expected HostedZoneId in distribution summary: %s", getDistRec.Body.String())
	}
	return distID, etag
}

func TestCloudFront_createDistributionWithTagsWrapper(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	oacID := createTestOAC(t, h)

	createDistReq := httptest.NewRequest(http.MethodPost, cfDistPrefix+"?WithTags", strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<DistributionConfigWithTags xmlns="http://cloudfront.amazonaws.com/doc/2020-05-31/">
  <DistributionConfig>
    <CallerReference>tf-cf-dist</CallerReference>
    <Comment>terraform distribution</Comment>
    <DefaultRootObject>index.html</DefaultRootObject>
    <Enabled>true</Enabled>
    <Origins>
      <Quantity>1</Quantity>
      <Items>
        <Origin>
          <Id>s3-origin</Id>
          <DomainName>demo-bucket.s3.amazonaws.com</DomainName>
          <OriginAccessControlId>`+oacID+`</OriginAccessControlId>
        </Origin>
      </Items>
    </Origins>
    <DefaultCacheBehavior>
      <TargetOriginId>s3-origin</TargetOriginId>
      <ViewerProtocolPolicy>redirect-to-https</ViewerProtocolPolicy>
    </DefaultCacheBehavior>
    <ViewerCertificate><CloudFrontDefaultCertificate>true</CloudFrontDefaultCertificate></ViewerCertificate>
  </DistributionConfig>
  <Tags><Items><Tag><Key>Project</Key><Value>demoapp</Value></Tag></Items></Tags>
</DistributionConfigWithTags>`))
	createDistReq.Header.Set("Content-Type", "application/xml")
	createDistRec := httptest.NewRecorder()
	h.ServeREST(createDistRec, createDistReq)
	if createDistRec.Code != http.StatusCreated {
		t.Fatalf("create distribution with tags status=%d body=%s", createDistRec.Code, createDistRec.Body.String())
	}
	distID := extractXMLTag(createDistRec.Body.String(), "Id")
	listReq := httptest.NewRequest(http.MethodGet, cfTagsPrefix+"?Resource=arn:aws:cloudfront::123456789012:distribution/"+distID, nil)
	listRec := httptest.NewRecorder()
	h.ServeREST(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list tags status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), "demoapp") {
		t.Fatalf("expected stored tag: %s", listRec.Body.String())
	}
}

func TestCloudFront_createDistributionWithTagsSDK(t *testing.T) {
	t.Parallel()
	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h := NewHandler(store, store, "us-east-1", "123456789012")
	srv := httptest.NewServer(http.HandlerFunc(h.ServeREST))
	t.Cleanup(srv.Close)

	ctx := context.Background()
	client := awscloudfront.New(awscloudfront.Options{
		Region:       "us-east-1",
		Credentials:  credentials.NewStaticCredentialsProvider("test", "secret", ""),
		BaseEndpoint: aws.String(srv.URL),
	})

	oacOut, err := client.CreateOriginAccessControl(ctx, &awscloudfront.CreateOriginAccessControlInput{
		OriginAccessControlConfig: &types.OriginAccessControlConfig{
			Name:                          aws.String("demo-oac"),
			OriginAccessControlOriginType: types.OriginAccessControlOriginTypesS3,
			SigningBehavior:               types.OriginAccessControlSigningBehaviorsAlways,
			SigningProtocol:               types.OriginAccessControlSigningProtocolsSigv4,
		},
	})
	if err != nil {
		t.Fatalf("create OAC: %v", err)
	}
	oacID := aws.ToString(oacOut.OriginAccessControl.Id)

	originID := "s3-origin"
	_, err = client.CreateDistributionWithTags(ctx, &awscloudfront.CreateDistributionWithTagsInput{
		DistributionConfigWithTags: &types.DistributionConfigWithTags{
			DistributionConfig: &types.DistributionConfig{
				CallerReference:   aws.String("tf-cf-dist"),
				Comment:           aws.String("terraform distribution"),
				Enabled:           aws.Bool(true),
				DefaultRootObject: aws.String("index.html"),
				PriceClass:        types.PriceClassPriceClassAll,
				Origins: &types.Origins{
					Quantity: aws.Int32(1),
					Items: []types.Origin{{
						Id:                    aws.String(originID),
						DomainName:            aws.String("demoapp-dev-cdn-origin.s3.amazonaws.com"),
						OriginAccessControlId: aws.String(oacID),
					}},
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
					MinTTL:   aws.Int64(0),
					ForwardedValues: &types.ForwardedValues{
						QueryString: aws.Bool(false),
						Cookies:     &types.CookiePreference{Forward: types.ItemSelectionNone},
					},
				},
				ViewerCertificate: &types.ViewerCertificate{
					CloudFrontDefaultCertificate: aws.Bool(true),
				},
			},
			Tags: &types.Tags{Items: []types.Tag{}},
		},
	})
	if err != nil {
		t.Fatalf("CreateDistributionWithTags: %v", err)
	}
}

func TestCloudFront_listTagsForResource(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	oacID := createTestOAC(t, h)
	distID, _ := createTestDistribution(t, h, oacID)

	listReq := httptest.NewRequest(http.MethodGet, cfTagsPrefix+"?Resource=arn:aws:cloudfront::123456789012:distribution/"+distID, nil)
	listRec := httptest.NewRecorder()
	h.ServeREST(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list tags status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), "<Items></Items>") {
		t.Fatalf("expected empty tag items: %s", listRec.Body.String())
	}

	missingReq := httptest.NewRequest(http.MethodGet, cfTagsPrefix+"?Resource=arn:aws:cloudfront::123456789012:distribution/E0000000000000", nil)
	missingRec := httptest.NewRecorder()
	h.ServeREST(missingRec, missingReq)
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing distribution, got %d", missingRec.Code)
	}
}

func TestCloudFront_getDistributionIncludesOriginGroups(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	oacID := createTestOAC(t, h)
	distID, _ := createTestDistribution(t, h, oacID)

	getReq := httptest.NewRequest(http.MethodGet, cfDistPrefix+"/"+distID, nil)
	getRec := httptest.NewRecorder()
	h.ServeREST(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get distribution status=%d body=%s", getRec.Code, getRec.Body.String())
	}
	if !strings.Contains(getRec.Body.String(), "<OriginGroups><Quantity>0</Quantity></OriginGroups>") {
		t.Fatalf("expected OriginGroups block: %s", getRec.Body.String())
	}
}

func TestCloudFront_createDistributionMissingOAC(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	createDistReq := httptest.NewRequest(http.MethodPost, cfDistPrefix, strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<DistributionConfig xmlns="http://cloudfront.amazonaws.com/doc/2020-05-31/">
  <CallerReference>bad-dist</CallerReference>
  <Enabled>true</Enabled>
  <Origins>
    <Quantity>1</Quantity>
    <Items>
      <Origin>
        <Id>s3-web</Id>
        <DomainName>demo-bucket.s3.amazonaws.com</DomainName>
        <OriginAccessControlId>E0000000000000</OriginAccessControlId>
      </Origin>
    </Items>
  </Origins>
  <DefaultCacheBehavior>
    <TargetOriginId>s3-web</TargetOriginId>
  </DefaultCacheBehavior>
</DistributionConfig>`))
	createDistReq.Header.Set("Content-Type", "text/xml")
	createDistRec := httptest.NewRecorder()
	h.ServeREST(createDistRec, createDistReq)
	if createDistRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing OAC, got %d body=%s", createDistRec.Code, createDistRec.Body.String())
	}
}

func TestCloudFront_listAndGetManagedCachePolicy(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	listReq := httptest.NewRequest(http.MethodGet, cfCachePolicyPrefix, nil)
	if !h.Handles(listReq) {
		t.Fatal("expected Handles true for ListCachePolicies")
	}
	listRec := httptest.NewRecorder()
	h.ServeREST(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("ListCachePolicies status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), "Managed-CachingOptimized") {
		t.Fatalf("expected managed caching optimized: %s", listRec.Body.String())
	}
	if !strings.Contains(listRec.Body.String(), "658327ea-f89d-4fab-a63d-7e88639e58f6") {
		t.Fatalf("expected caching optimized id: %s", listRec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, cfCachePolicyPrefix+"/658327ea-f89d-4fab-a63d-7e88639e58f6", nil)
	getRec := httptest.NewRecorder()
	h.ServeREST(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GetCachePolicy status=%d body=%s", getRec.Code, getRec.Body.String())
	}
	if getRec.Header().Get("ETag") == "" {
		t.Fatalf("expected ETag on GetCachePolicy")
	}
	if extractXMLTag(getRec.Body.String(), "Name") != "Managed-CachingOptimized" {
		t.Fatalf("unexpected get policy body: %s", getRec.Body.String())
	}

	missingReq := httptest.NewRequest(http.MethodGet, cfCachePolicyPrefix+"/missing-policy", nil)
	missingRec := httptest.NewRecorder()
	h.ServeREST(missingRec, missingReq)
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("missing policy status=%d body=%s", missingRec.Code, missingRec.Body.String())
	}
	if !strings.Contains(missingRec.Body.String(), "NoSuchCachePolicy") {
		t.Fatalf("missing policy error: %s", missingRec.Body.String())
	}
}

func TestCloudFront_webProdMinCacheBehaviorRoundTrip(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	oacID := createTestOAC(t, h)

	createDistReq := httptest.NewRequest(http.MethodPost, cfDistPrefix, strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<DistributionConfig xmlns="http://cloudfront.amazonaws.com/doc/2020-05-31/">
  <CallerReference>demo-cf-web-prod-min</CallerReference>
  <Comment>web prod min shape</Comment>
  <DefaultRootObject>index.html</DefaultRootObject>
  <Enabled>true</Enabled>
  <IsIPV6Enabled>true</IsIPV6Enabled>
  <Origins>
    <Quantity>1</Quantity>
    <Items>
      <Origin>
        <Id>s3-origin</Id>
        <DomainName>demo-bucket.s3.amazonaws.com</DomainName>
        <OriginAccessControlId>`+oacID+`</OriginAccessControlId>
      </Origin>
    </Items>
  </Origins>
  <DefaultCacheBehavior>
    <TargetOriginId>s3-origin</TargetOriginId>
    <ViewerProtocolPolicy>redirect-to-https</ViewerProtocolPolicy>
    <AllowedMethods>
      <Quantity>3</Quantity>
      <Items><Method>GET</Method><Method>HEAD</Method><Method>OPTIONS</Method></Items>
      <CachedMethods><Quantity>2</Quantity><Items><Method>GET</Method><Method>HEAD</Method></Items></CachedMethods>
    </AllowedMethods>
    <Compress>true</Compress>
    <CachePolicyId>658327ea-f89d-4fab-a63d-7e88639e58f6</CachePolicyId>
  </DefaultCacheBehavior>
  <Aliases><Quantity>1</Quantity><Items><CNAME>cdn.demo.local</CNAME></Items></Aliases>
  <ViewerCertificate>
    <ACMCertificateArn>arn:aws:acm:us-east-1:000000000000:certificate/demo</ACMCertificateArn>
    <SSLSupportMethod>sni-only</SSLSupportMethod>
    <MinimumProtocolVersion>TLSv1.2_2021</MinimumProtocolVersion>
  </ViewerCertificate>
  <CustomErrorResponses>
    <Quantity>1</Quantity>
    <Items>
      <CustomErrorResponse>
        <ErrorCode>403</ErrorCode>
        <ResponseCode>200</ResponseCode>
        <ResponsePagePath>/index.html</ResponsePagePath>
        <ErrorCachingMinTTL>0</ErrorCachingMinTTL>
      </CustomErrorResponse>
    </Items>
  </CustomErrorResponses>
  <Restrictions><GeoRestriction><RestrictionType>none</RestrictionType></GeoRestriction></Restrictions>
</DistributionConfig>`))
	createDistReq.Header.Set("Content-Type", "text/xml")
	createDistRec := httptest.NewRecorder()
	h.ServeREST(createDistRec, createDistReq)
	if createDistRec.Code != http.StatusCreated {
		t.Fatalf("create distribution status=%d body=%s", createDistRec.Code, createDistRec.Body.String())
	}
	body := createDistRec.Body.String()
	if !strings.Contains(body, "<AllowedMethods>") || !strings.Contains(body, "<CachedMethods>") {
		t.Fatalf("create response missing AllowedMethods/CachedMethods: %s", body)
	}
	if !strings.Contains(body, "<FunctionAssociations>") {
		t.Fatalf("create response missing FunctionAssociations: %s", body)
	}
	distID := extractXMLTag(body, "Id")
	getReq := httptest.NewRequest(http.MethodGet, cfDistPrefix+"/"+distID, nil)
	getRec := httptest.NewRecorder()
	h.ServeREST(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get distribution status=%d body=%s", getRec.Code, getRec.Body.String())
	}
	if !strings.Contains(getRec.Body.String(), "658327ea-f89d-4fab-a63d-7e88639e58f6") {
		t.Fatalf("get distribution missing CachePolicyId: %s", getRec.Body.String())
	}
}

func TestCloudFront_distributionCachePolicyIdRoundTrip(t *testing.T) {
	t.Parallel()
	h := testHandler(t)

	createOACReq := httptest.NewRequest(http.MethodPost, cfOACPrefix, strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<OriginAccessControlConfig xmlns="http://cloudfront.amazonaws.com/doc/2020-05-31/">
  <Name>demo-cache-oac</Name>
  <OriginAccessControlOriginType>s3</OriginAccessControlOriginType>
  <SigningBehavior>always</SigningBehavior>
  <SigningProtocol>sigv4</SigningProtocol>
</OriginAccessControlConfig>`))
	createOACRec := httptest.NewRecorder()
	h.ServeREST(createOACRec, createOACReq)
	if createOACRec.Code != http.StatusCreated {
		t.Fatalf("create OAC status=%d body=%s", createOACRec.Code, createOACRec.Body.String())
	}
	oacID := extractXMLTag(createOACRec.Body.String(), "Id")

	createDistReq := httptest.NewRequest(http.MethodPost, cfDistPrefix, strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<DistributionConfig xmlns="http://cloudfront.amazonaws.com/doc/2020-05-31/">
  <CallerReference>demo-cf-cache-policy</CallerReference>
  <Comment>cache policy distribution</Comment>
  <Enabled>true</Enabled>
  <Origins>
    <Quantity>1</Quantity>
    <Items>
      <Origin>
        <Id>s3-web</Id>
        <DomainName>demo-bucket.s3.amazonaws.com</DomainName>
        <OriginAccessControlId>`+oacID+`</OriginAccessControlId>
      </Origin>
    </Items>
  </Origins>
  <DefaultCacheBehavior>
    <TargetOriginId>s3-web</TargetOriginId>
    <ViewerProtocolPolicy>redirect-to-https</ViewerProtocolPolicy>
    <CachePolicyId>658327ea-f89d-4fab-a63d-7e88639e58f6</CachePolicyId>
    <AllowedMethods><Quantity>2</Quantity><Items><Method>GET</Method><Method>HEAD</Method></Items></AllowedMethods>
    <Compress>true</Compress>
  </DefaultCacheBehavior>
  <ViewerCertificate><CloudFrontDefaultCertificate>true</CloudFrontDefaultCertificate></ViewerCertificate>
</DistributionConfig>`))
	createDistReq.Header.Set("Content-Type", "text/xml")
	createDistRec := httptest.NewRecorder()
	h.ServeREST(createDistRec, createDistReq)
	if createDistRec.Code != http.StatusCreated {
		t.Fatalf("create distribution status=%d body=%s", createDistRec.Code, createDistRec.Body.String())
	}
	distID := extractXMLTag(createDistRec.Body.String(), "Id")
	if !strings.Contains(createDistRec.Body.String(), "658327ea-f89d-4fab-a63d-7e88639e58f6") {
		t.Fatalf("create response missing CachePolicyId: %s", createDistRec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, cfDistPrefix+"/"+distID+"/config", nil)
	getRec := httptest.NewRecorder()
	h.ServeREST(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get config status=%d body=%s", getRec.Code, getRec.Body.String())
	}
	if !strings.Contains(getRec.Body.String(), "658327ea-f89d-4fab-a63d-7e88639e58f6") {
		t.Fatalf("get config missing CachePolicyId: %s", getRec.Body.String())
	}
}

func TestCloudFront_tagResourceAndIPv6CustomErrors(t *testing.T) {
	t.Parallel()
	h := testHandler(t)
	oacID := createTestOAC(t, h)

	createDistReq := httptest.NewRequest(http.MethodPost, cfDistPrefix, strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<DistributionConfig xmlns="http://cloudfront.amazonaws.com/doc/2020-05-31/">
  <CallerReference>demo-cf-ipv6</CallerReference>
  <Enabled>true</Enabled>
  <IsIPV6Enabled>true</IsIPV6Enabled>
  <Origins>
    <Quantity>1</Quantity>
    <Items>
      <Origin>
        <Id>s3-web</Id>
        <DomainName>demo-bucket.s3.amazonaws.com</DomainName>
        <OriginAccessControlId>`+oacID+`</OriginAccessControlId>
      </Origin>
    </Items>
  </Origins>
  <DefaultCacheBehavior>
    <TargetOriginId>s3-web</TargetOriginId>
    <ViewerProtocolPolicy>redirect-to-https</ViewerProtocolPolicy>
  </DefaultCacheBehavior>
  <CustomErrorResponses>
    <Quantity>1</Quantity>
    <Items>
      <CustomErrorResponse>
        <ErrorCode>403</ErrorCode>
        <ResponseCode>200</ResponseCode>
        <ResponsePagePath>/index.html</ResponsePagePath>
        <ErrorCachingMinTTL>0</ErrorCachingMinTTL>
      </CustomErrorResponse>
    </Items>
  </CustomErrorResponses>
  <ViewerCertificate><CloudFrontDefaultCertificate>true</CloudFrontDefaultCertificate></ViewerCertificate>
</DistributionConfig>`))
	createDistReq.Header.Set("Content-Type", "text/xml")
	createDistRec := httptest.NewRecorder()
	h.ServeREST(createDistRec, createDistReq)
	if createDistRec.Code != http.StatusCreated {
		t.Fatalf("create distribution status=%d body=%s", createDistRec.Code, createDistRec.Body.String())
	}
	distID := extractXMLTag(createDistRec.Body.String(), "Id")
	if !strings.Contains(createDistRec.Body.String(), "<IsIPV6Enabled>true</IsIPV6Enabled>") {
		t.Fatalf("create missing IPv6: %s", createDistRec.Body.String())
	}
	if !strings.Contains(createDistRec.Body.String(), "<ErrorCachingMinTTL>0</ErrorCachingMinTTL>") {
		t.Fatalf("create missing error TTL: %s", createDistRec.Body.String())
	}

	tagReq := httptest.NewRequest(http.MethodPost, cfTagsPrefix+"?Resource=arn:aws:cloudfront::123456789012:distribution/"+distID, strings.NewReader(`<Tags><Items><Tag><Key>ManagedBy</Key><Value>terraform</Value></Tag></Items></Tags>`))
	if !h.Handles(tagReq) {
		t.Fatal("expected Handles true for TagResource")
	}
	tagRec := httptest.NewRecorder()
	h.ServeREST(tagRec, tagReq)
	if tagRec.Code != http.StatusNoContent {
		t.Fatalf("TagResource status=%d body=%s", tagRec.Code, tagRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, cfTagsPrefix+"?Resource=arn:aws:cloudfront::123456789012:distribution/"+distID, nil)
	listRec := httptest.NewRecorder()
	h.ServeREST(listRec, listReq)
	if !strings.Contains(listRec.Body.String(), "terraform") {
		t.Fatalf("list tags missing merge: %s", listRec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, cfDistPrefix+"/"+distID+"/config", nil)
	getRec := httptest.NewRecorder()
	h.ServeREST(getRec, getReq)
	if !strings.Contains(getRec.Body.String(), "<IsIPV6Enabled>true</IsIPV6Enabled>") {
		t.Fatalf("get config missing IPv6: %s", getRec.Body.String())
	}
	if !strings.Contains(getRec.Body.String(), "<ErrorCachingMinTTL>0</ErrorCachingMinTTL>") {
		t.Fatalf("get config missing error TTL: %s", getRec.Body.String())
	}
}

func TestCloudFront_viewerServesS3Origin(t *testing.T) {
	t.Parallel()

	store, err := state.OpenSQLite(config.State{Driver: "sqlite", Path: ":memory:"})
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	s3h := s3.NewHandler(nil, config.Auth{Region: "us-east-1"}, store)
	createBucket := httptest.NewRequest(http.MethodPut, "/web-bucket", nil)
	createRec := httptest.NewRecorder()
	s3h.ServeHTTP(createRec, createBucket)
	if createRec.Code != http.StatusOK {
		t.Fatalf("CreateBucket status=%d", createRec.Code)
	}
	putIndex := httptest.NewRequest(http.MethodPut, "/web-bucket/index.html", strings.NewReader("<html>hello</html>"))
	putIndex.Header.Set("Content-Type", "text/html")
	putRec := httptest.NewRecorder()
	s3h.ServeHTTP(putRec, putIndex)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PutObject index status=%d", putRec.Code)
	}
	putJS := httptest.NewRequest(http.MethodPut, "/web-bucket/assets/app.js", strings.NewReader("console.log(1)"))
	putJS.Header.Set("Content-Type", "application/javascript")
	putJSRec := httptest.NewRecorder()
	s3h.ServeHTTP(putJSRec, putJS)
	if putJSRec.Code != http.StatusOK {
		t.Fatalf("PutObject js status=%d", putJSRec.Code)
	}

	cfh := NewHandler(store, store, "us-east-1", "123456789012")
	oacID := createTestOAC(t, cfh)
	distBody := createDistRecBody(t, cfh, oacID, "web-bucket.s3.amazonaws.com", "cdn.demo.local")
	cfDomain := extractXMLTag(distBody, "DomainName")
	if cfDomain == "" {
		t.Fatalf("missing cloudfront domain in: %s", distBody)
	}

	root := protocol.NewRootHandler(nil, cfh, nil, nil, s3h, nil, nil, http.NotFoundHandler())
	srv := httptest.NewServer(root)
	t.Cleanup(srv.Close)

	rootReq, err := http.NewRequest(http.MethodGet, srv.URL+"/", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	rootReq.Host = cfDomain
	rootRes, err := http.DefaultClient.Do(rootReq)
	if err != nil {
		t.Fatalf("viewer root GET: %v", err)
	}
	defer rootRes.Body.Close()
	if rootRes.StatusCode != http.StatusOK {
		t.Fatalf("viewer root status=%d", rootRes.StatusCode)
	}
	rootBody, _ := io.ReadAll(rootRes.Body)
	if !strings.Contains(string(rootBody), "hello") {
		t.Fatalf("viewer root body=%q", string(rootBody))
	}

	assetReq, err := http.NewRequest(http.MethodGet, srv.URL+"/assets/app.js", nil)
	if err != nil {
		t.Fatalf("NewRequest asset: %v", err)
	}
	assetReq.Host = cfDomain
	assetRes, err := http.DefaultClient.Do(assetReq)
	if err != nil {
		t.Fatalf("viewer asset GET: %v", err)
	}
	defer assetRes.Body.Close()
	if assetRes.StatusCode != http.StatusOK {
		t.Fatalf("viewer asset status=%d", assetRes.StatusCode)
	}
	assetBody, _ := io.ReadAll(assetRes.Body)
	if string(assetBody) != "console.log(1)" {
		t.Fatalf("viewer asset body=%q", string(assetBody))
	}

	aliasReq, err := http.NewRequest(http.MethodGet, srv.URL+"/index.html", nil)
	if err != nil {
		t.Fatalf("NewRequest alias: %v", err)
	}
	aliasReq.Host = "cdn.demo.local"
	aliasRes, err := http.DefaultClient.Do(aliasReq)
	if err != nil {
		t.Fatalf("viewer alias GET: %v", err)
	}
	defer aliasRes.Body.Close()
	if aliasRes.StatusCode != http.StatusOK {
		t.Fatalf("viewer alias status=%d", aliasRes.StatusCode)
	}
}

func createDistRecBody(t *testing.T, h *Handler, oacID, originDomain, alias string) string {
	t.Helper()
	aliasXML := ""
	if alias != "" {
		aliasXML = `<Aliases><Quantity>1</Quantity><Items><CNAME>` + alias + `</CNAME></Items></Aliases>`
	}
	createDistReq := httptest.NewRequest(http.MethodPost, cfDistPrefix, strings.NewReader(`<?xml version="1.0" encoding="UTF-8"?>
<DistributionConfig xmlns="http://cloudfront.amazonaws.com/doc/2020-05-31/">
  <CallerReference>viewer-test</CallerReference>
  <DefaultRootObject>index.html</DefaultRootObject>
  <Enabled>true</Enabled>
  <Origins>
    <Quantity>1</Quantity>
    <Items>
      <Origin>
        <Id>s3-web</Id>
        <DomainName>`+originDomain+`</DomainName>
        <OriginAccessControlId>`+oacID+`</OriginAccessControlId>
      </Origin>
    </Items>
  </Origins>
  <DefaultCacheBehavior>
    <TargetOriginId>s3-web</TargetOriginId>
    <ViewerProtocolPolicy>allow-all</ViewerProtocolPolicy>
  </DefaultCacheBehavior>
  `+aliasXML+`
  <ViewerCertificate><CloudFrontDefaultCertificate>true</CloudFrontDefaultCertificate></ViewerCertificate>
</DistributionConfig>`))
	createDistReq.Header.Set("Content-Type", "text/xml")
	createDistRec := httptest.NewRecorder()
	h.ServeREST(createDistRec, createDistReq)
	if createDistRec.Code != http.StatusCreated {
		t.Fatalf("create distribution status=%d body=%s", createDistRec.Code, createDistRec.Body.String())
	}
	return createDistRec.Body.String()
}

func extractXMLTag(body, tag string) string {
	open := "<" + tag + ">"
	close := "</" + tag + ">"
	start := strings.Index(body, open)
	if start < 0 {
		return ""
	}
	start += len(open)
	end := strings.Index(body[start:], close)
	if end < 0 {
		return ""
	}
	return body[start : start+end]
}
