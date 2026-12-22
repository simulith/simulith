package seed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	demoCloudFrontOACID              = "E0DEMOOAC00001"
	demoCloudFrontDistributionID     = "E0DEMOCF00001"
	demoCloudFrontDistributionDomain = "d0democdn00001.cloudfront.net"
)

func applyCloudFront(ctx context.Context, store *state.SQLiteStore, fixture CloudFrontFixture, opts ApplyOptions) error {
	if len(fixture.OriginAccessControls) == 0 && len(fixture.Distributions) == 0 {
		return nil
	}

	accountID := opts.AccountID
	if accountID == "" {
		accountID = defaultAccountID
	}

	for i, oacFix := range fixture.OriginAccessControls {
		id := strings.TrimSpace(oacFix.ID)
		if id == "" {
			return fmt.Errorf("cloudfront.originAccessControls[%d].id is required for seed stability", i)
		}
		name := strings.TrimSpace(oacFix.Name)
		if name == "" {
			return fmt.Errorf("cloudfront.originAccessControls[%d].name is required", i)
		}
		if _, err := store.GetOAC(ctx, id); err == nil {
			return fmt.Errorf("cloudfront.originAccessControls[%d] %q already exists", i, id)
		} else if !errors.Is(err, state.ErrCloudFrontOACNotFound) {
			return fmt.Errorf("cloudfront.originAccessControls[%d] %q: %w", i, id, err)
		}

		originType := strings.TrimSpace(oacFix.OriginType)
		if originType == "" {
			originType = "s3"
		}
		signingBehavior := strings.TrimSpace(oacFix.SigningBehavior)
		if signingBehavior == "" {
			signingBehavior = "always"
		}
		signingProtocol := strings.TrimSpace(oacFix.SigningProtocol)
		if signingProtocol == "" {
			signingProtocol = "sigv4"
		}

		now := time.Now().UTC().Format(time.RFC3339)
		if err := store.CreateOAC(ctx, state.StoredCloudFrontOAC{
			ID:              id,
			Name:            name,
			Description:     strings.TrimSpace(oacFix.Description),
			OriginType:      originType,
			SigningBehavior: signingBehavior,
			SigningProtocol: signingProtocol,
			CreatedAt:       now,
		}); err != nil {
			return fmt.Errorf("cloudfront.originAccessControls[%d] %q: %w", i, id, err)
		}
	}

	for i, distFix := range fixture.Distributions {
		id := strings.TrimSpace(distFix.ID)
		if id == "" {
			return fmt.Errorf("cloudfront.distributions[%d].id is required for seed stability", i)
		}
		domainName := strings.TrimSpace(distFix.DomainName)
		if domainName == "" {
			return fmt.Errorf("cloudfront.distributions[%d].domainName is required", i)
		}
		callerRef := strings.TrimSpace(distFix.CallerReference)
		if callerRef == "" {
			return fmt.Errorf("cloudfront.distributions[%d].callerReference is required", i)
		}
		originID := strings.TrimSpace(distFix.OriginID)
		if originID == "" {
			return fmt.Errorf("cloudfront.distributions[%d].originId is required", i)
		}
		originDomain := strings.TrimSpace(distFix.OriginDomainName)
		if originDomain == "" {
			return fmt.Errorf("cloudfront.distributions[%d].originDomainName is required", i)
		}
		oacID := strings.TrimSpace(distFix.OriginAccessControlID)
		if oacID == "" {
			return fmt.Errorf("cloudfront.distributions[%d].originAccessControlId is required", i)
		}
		if _, err := store.GetOAC(ctx, oacID); err != nil {
			if errors.Is(err, state.ErrCloudFrontOACNotFound) {
				return fmt.Errorf("cloudfront.distributions[%d] originAccessControlId %q not found", i, oacID)
			}
			return fmt.Errorf("cloudfront.distributions[%d] originAccessControlId %q: %w", i, oacID, err)
		}

		if _, err := store.GetDistribution(ctx, id); err == nil {
			return fmt.Errorf("cloudfront.distributions[%d] %q already exists", i, id)
		} else if !errors.Is(err, state.ErrCloudFrontDistributionNotFound) {
			return fmt.Errorf("cloudfront.distributions[%d] %q: %w", i, id, err)
		}

		enabled := "true"
		if distFix.Enabled != nil && !*distFix.Enabled {
			enabled = "false"
		}
		targetOriginID := strings.TrimSpace(distFix.TargetOriginID)
		if targetOriginID == "" {
			targetOriginID = originID
		}
		viewerProtocolPolicy := strings.TrimSpace(distFix.ViewerProtocolPolicy)
		if viewerProtocolPolicy == "" {
			viewerProtocolPolicy = "redirect-to-https"
		}

		configJSON, err := json.Marshal(seedCloudFrontDistributionConfig{
			CallerReference:   callerRef,
			Comment:           strings.TrimSpace(distFix.Comment),
			DefaultRootObject: strings.TrimSpace(distFix.DefaultRootObject),
			Enabled:           enabled,
			Origins: seedCloudFrontOrigins{
				Quantity: 1,
				Items: []seedCloudFrontOrigin{{
					Id:                    originID,
					DomainName:            originDomain,
					OriginAccessControlId: oacID,
				}},
			},
			DefaultCacheBehavior: seedCloudFrontDefaultCacheBehavior{
				TargetOriginId:       targetOriginID,
				ViewerProtocolPolicy: viewerProtocolPolicy,
			},
			ViewerCertificate: seedCloudFrontViewerCertificate{
				CloudFrontDefaultCertificate: "true",
			},
		})
		if err != nil {
			return fmt.Errorf("cloudfront.distributions[%d]: marshal config: %w", i, err)
		}

		now := time.Now().UTC().Format(time.RFC3339)
		dist := state.StoredCloudFrontDistribution{
			ID:               id,
			ARN:              seedCloudFrontDistributionARN(accountID, id),
			DomainName:       domainName,
			Status:           "Deployed",
			CallerReference:  callerRef,
			ConfigJSON:       string(configJSON),
			ETag:             "E" + id,
			CreatedAt:        now,
			LastModifiedTime: now,
		}
		if err := store.CreateDistribution(ctx, dist); err != nil {
			return fmt.Errorf("cloudfront.distributions[%d] %q: %w", i, id, err)
		}
	}

	return nil
}

func seedCloudFrontDistributionARN(accountID, distributionID string) string {
	return fmt.Sprintf("arn:aws:cloudfront::%s:distribution/%s", accountID, distributionID)
}

type seedCloudFrontDistributionConfig struct {
	CallerReference      string                             `json:"CallerReference"`
	Comment              string                             `json:"Comment"`
	DefaultRootObject    string                             `json:"DefaultRootObject"`
	Enabled              string                             `json:"Enabled"`
	Origins              seedCloudFrontOrigins              `json:"Origins"`
	DefaultCacheBehavior seedCloudFrontDefaultCacheBehavior `json:"DefaultCacheBehavior"`
	ViewerCertificate    seedCloudFrontViewerCertificate    `json:"ViewerCertificate"`
}

type seedCloudFrontOrigins struct {
	Quantity int                   `json:"Quantity"`
	Items    []seedCloudFrontOrigin `json:"Items"`
}

type seedCloudFrontOrigin struct {
	Id                    string `json:"Id"`
	DomainName            string `json:"DomainName"`
	OriginAccessControlId string `json:"OriginAccessControlId"`
}

type seedCloudFrontDefaultCacheBehavior struct {
	TargetOriginId       string `json:"TargetOriginId"`
	ViewerProtocolPolicy string `json:"ViewerProtocolPolicy"`
}

type seedCloudFrontViewerCertificate struct {
	CloudFrontDefaultCertificate string `json:"CloudFrontDefaultCertificate"`
}
