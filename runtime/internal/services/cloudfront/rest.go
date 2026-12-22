package cloudfront

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/simulith/simulith/runtime/internal/state"
)

const (
	cfAPIPrefix  = "/2020-05-31"
	cfOACPrefix  = cfAPIPrefix + "/origin-access-control"
	cfDistPrefix = cfAPIPrefix + "/distribution"
	cfTagsPrefix = cfAPIPrefix + "/tagging"
	cfXMLNS      = "http://cloudfront.amazonaws.com/doc/2020-05-31/"
)

type oacConfig struct {
	Name                          string `xml:"Name"`
	Description                   string `xml:"Description"`
	OriginAccessControlOriginType string `xml:"OriginAccessControlOriginType"`
	SigningBehavior               string `xml:"SigningBehavior"`
	SigningProtocol               string `xml:"SigningProtocol"`
}

type distributionConfig struct {
	CallerReference      string                  `xml:"CallerReference"`
	Comment              string                  `xml:"Comment"`
	DefaultRootObject    string                  `xml:"DefaultRootObject"`
	Enabled              string                  `xml:"Enabled"`
	IsIPV6Enabled        string                  `xml:"IsIPV6Enabled"`
	Origins              originsXML              `xml:"Origins"`
	DefaultCacheBehavior defaultCacheBehaviorXML `xml:"DefaultCacheBehavior"`
	Aliases              aliasesXML              `xml:"Aliases"`
	ViewerCertificate    viewerCertificateXML    `xml:"ViewerCertificate"`
	Restrictions         restrictionsXML         `xml:"Restrictions"`
	CustomErrorResponses customErrorResponsesXML `xml:"CustomErrorResponses"`
	PriceClass           string                  `xml:"PriceClass"`
}

type originsXML struct {
	Quantity int         `xml:"Quantity"`
	Items    []originXML `xml:"Items>Origin"`
}

type originXML struct {
	Id                    string `xml:"Id"`
	DomainName            string `xml:"DomainName"`
	OriginAccessControlId string `xml:"OriginAccessControlId"`
	S3OriginConfig        *struct {
		OriginAccessIdentity string `xml:"OriginAccessIdentity"`
	} `xml:"S3OriginConfig"`
}

type defaultCacheBehaviorXML struct {
	TargetOriginId       string     `xml:"TargetOriginId"`
	ViewerProtocolPolicy string     `xml:"ViewerProtocolPolicy"`
	AllowedMethods       methodsXML `xml:"AllowedMethods"`
	CachedMethods        methodsXML `xml:"CachedMethods"`
	Compress             string     `xml:"Compress"`
	CachePolicyId        string     `xml:"CachePolicyId" json:"CachePolicyId,omitempty"`
	ForwardedValues      *struct {
		QueryString string `xml:"QueryString"`
		Cookies     struct {
			Forward string `xml:"Forward"`
		} `xml:"Cookies"`
	} `xml:"ForwardedValues"`
}

type methodsXML struct {
	Quantity      int      `xml:"Quantity"`
	Items         []string `xml:"Items>Method"`
	CachedMethods *struct {
		Quantity int      `xml:"Quantity"`
		Items    []string `xml:"Items>Method"`
	} `xml:"CachedMethods"`
}

type aliasesXML struct {
	Quantity int      `xml:"Quantity"`
	Items    []string `xml:"Items>CNAME"`
}

type viewerCertificateXML struct {
	CloudFrontDefaultCertificate string `xml:"CloudFrontDefaultCertificate"`
	ACMCertificateArn            string `xml:"ACMCertificateArn"`
	SSLSupportMethod             string `xml:"SSLSupportMethod"`
	MinimumProtocolVersion       string `xml:"MinimumProtocolVersion"`
}

type restrictionsXML struct {
	GeoRestriction struct {
		RestrictionType string `xml:"RestrictionType"`
		Quantity        int    `xml:"Quantity"`
	} `xml:"GeoRestriction"`
}

type customErrorResponsesXML struct {
	Quantity int `xml:"Quantity"`
	Items    []struct {
		ErrorCode          int    `xml:"ErrorCode"`
		ResponseCode       string `xml:"ResponseCode"`
		ResponsePagePath   string `xml:"ResponsePagePath"`
		ErrorCachingMinTTL string `xml:"ErrorCachingMinTTL"`
	} `xml:"Items>CustomErrorResponse"`
}

// IsCloudFrontRESTRequest reports whether r is a CloudFront REST API call.
func IsCloudFrontRESTRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	path := strings.TrimSuffix(r.URL.Path, "/")
	if path == cfCachePolicyPrefix {
		return r.Method == http.MethodGet
	}
	if strings.HasPrefix(path, cfCachePolicyPrefix+"/") {
		return r.Method == http.MethodGet
	}
	if path == cfOACPrefix {
		return r.Method == http.MethodPost
	}
	if strings.HasPrefix(path, cfOACPrefix+"/") {
		switch r.Method {
		case http.MethodGet, http.MethodDelete:
			return true
		default:
			return false
		}
	}
	if path == cfDistPrefix {
		return r.Method == http.MethodGet || r.Method == http.MethodPost
	}
	if path == cfTagsPrefix {
		return r.Method == http.MethodGet || r.Method == http.MethodPost
	}
	if strings.HasPrefix(path, cfDistPrefix+"/") {
		switch r.Method {
		case http.MethodGet, http.MethodPut, http.MethodDelete:
			return true
		default:
			return false
		}
	}
	return false
}

// Handles reports whether r should be served by the CloudFront handler.
func (h *Handler) Handles(r *http.Request) bool {
	return IsCloudFrontRESTRequest(r) || IsViewerRequest(r, h.Store)
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if IsCloudFrontRESTRequest(r) {
		h.ServeREST(w, r)
		return
	}
	h.serveViewer(w, r)
}

// ServeREST handles CloudFront REST/XML requests.
func (h *Handler) ServeREST(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case isCachePolicyListRequest(path, r.Method):
		h.serveListCachePolicies(w, r)
	case isCachePolicyGetRequest(path, r.Method):
		h.serveGetCachePolicy(w, r, strings.TrimPrefix(path, cfCachePolicyPrefix+"/"))
	case path == cfOACPrefix && r.Method == http.MethodPost:
		h.serveCreateOriginAccessControl(w, r)
	case strings.HasPrefix(path, cfOACPrefix+"/") && r.Method == http.MethodGet:
		h.serveGetOriginAccessControl(w, r, strings.TrimPrefix(path, cfOACPrefix+"/"))
	case strings.HasPrefix(path, cfOACPrefix+"/") && r.Method == http.MethodDelete:
		h.serveDeleteOriginAccessControl(w, r, strings.TrimPrefix(path, cfOACPrefix+"/"))
	case path == cfDistPrefix && r.Method == http.MethodPost:
		h.serveCreateDistribution(w, r)
	case path == cfTagsPrefix && r.Method == http.MethodPost:
		h.serveTagResource(w, r)
	case path == cfTagsPrefix && r.Method == http.MethodGet:
		h.serveListTagsForResource(w, r)
	case path == cfDistPrefix && r.Method == http.MethodGet:
		h.serveListDistributions(w, r)
	case strings.HasSuffix(path, "/config") && strings.HasPrefix(path, cfDistPrefix+"/") && r.Method == http.MethodGet:
		id := strings.TrimSuffix(strings.TrimPrefix(path, cfDistPrefix+"/"), "/config")
		h.serveGetDistributionConfig(w, r, id)
	case strings.HasSuffix(path, "/config") && strings.HasPrefix(path, cfDistPrefix+"/") && r.Method == http.MethodPut:
		id := strings.TrimSuffix(strings.TrimPrefix(path, cfDistPrefix+"/"), "/config")
		h.serveUpdateDistribution(w, r, id)
	case strings.HasPrefix(path, cfDistPrefix+"/") && r.Method == http.MethodGet:
		h.serveGetDistribution(w, r, strings.TrimPrefix(path, cfDistPrefix+"/"))
	case strings.HasPrefix(path, cfDistPrefix+"/") && r.Method == http.MethodDelete:
		h.serveDeleteDistribution(w, r, strings.TrimPrefix(path, cfDistPrefix+"/"))
	default:
		http.NotFound(w, r)
	}
}

func (h *Handler) serveCreateOriginAccessControl(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "InvalidArgument", "Unable to read request body")
		return
	}
	var cfg oacConfig
	if err := xml.Unmarshal(body, &cfg); err != nil {
		writeRESTError(w, http.StatusBadRequest, "InvalidArgument", "invalid request body")
		return
	}
	oac, err := h.createOriginAccessControl(r.Context(), cfg)
	if err != nil {
		writeRESTErrorFromErr(w, err)
		return
	}
	writeRESTXMLStatus(w, http.StatusCreated, buildCreateOACResponse(oac))
}

func (h *Handler) serveGetOriginAccessControl(w http.ResponseWriter, r *http.Request, id string) {
	oac, err := h.getOriginAccessControl(r.Context(), id)
	if err != nil {
		writeRESTErrorFromErr(w, err)
		return
	}
	writeRESTXML(w, buildGetOACResponse(oac))
}

func (h *Handler) serveCreateDistribution(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "InvalidArgument", "Unable to read request body")
		return
	}
	cfg, tags, err := parseCreateDistributionBody(body)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "InvalidArgument", "invalid request body")
		return
	}
	dist, err := h.createDistribution(r.Context(), cfg, tags)
	if err != nil {
		writeRESTErrorFromErr(w, err)
		return
	}
	writeRESTXMLStatus(w, http.StatusCreated, buildCreateDistributionResponse(dist))
}

func (h *Handler) serveListTagsForResource(w http.ResponseWriter, r *http.Request) {
	resource := r.URL.Query().Get("Resource")
	id, ok := distributionIDFromARN(resource)
	if !ok {
		writeRESTError(w, http.StatusBadRequest, "InvalidArgument", "Resource is required")
		return
	}
	dist, err := h.getDistribution(r.Context(), id)
	if err != nil {
		writeRESTErrorFromErr(w, err)
		return
	}
	writeRESTXML(w, buildTagsResponse(dist.TagsJSON))
}

func distributionIDFromARN(arn string) (string, bool) {
	const prefix = "arn:aws:cloudfront::"
	if !strings.HasPrefix(arn, prefix) {
		return "", false
	}
	rest := strings.TrimPrefix(arn, prefix)
	parts := strings.SplitN(rest, ":", 2)
	if len(parts) != 2 {
		return "", false
	}
	const distPrefix = "distribution/"
	if !strings.HasPrefix(parts[1], distPrefix) {
		return "", false
	}
	id := strings.TrimPrefix(parts[1], distPrefix)
	if id == "" {
		return "", false
	}
	return id, true
}

func (h *Handler) serveGetDistribution(w http.ResponseWriter, r *http.Request, id string) {
	dist, err := h.getDistribution(r.Context(), id)
	if err != nil {
		writeRESTErrorFromErr(w, err)
		return
	}
	w.Header().Set("ETag", dist.ETag)
	writeRESTXML(w, buildGetDistributionResponse(dist))
}

func (h *Handler) serveGetDistributionConfig(w http.ResponseWriter, r *http.Request, id string) {
	dist, err := h.getDistribution(r.Context(), id)
	if err != nil {
		writeRESTErrorFromErr(w, err)
		return
	}
	w.Header().Set("ETag", dist.ETag)
	writeRESTXML(w, buildGetDistributionConfigResponse(dist))
}

func (h *Handler) serveUpdateDistribution(w http.ResponseWriter, r *http.Request, id string) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "InvalidArgument", "Unable to read request body")
		return
	}
	cfg, err := parseDistributionConfigBody(body)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "InvalidArgument", "invalid request body")
		return
	}
	dist, err := h.updateDistribution(r.Context(), id, cfg, r.Header.Get("If-Match"))
	if err != nil {
		writeRESTErrorFromErr(w, err)
		return
	}
	w.Header().Set("ETag", dist.ETag)
	writeRESTXML(w, buildUpdateDistributionResponse(dist))
}

func (h *Handler) serveDeleteDistribution(w http.ResponseWriter, r *http.Request, id string) {
	if err := h.deleteDistribution(r.Context(), id, r.Header.Get("If-Match")); err != nil {
		writeRESTErrorFromErr(w, err)
		return
	}
	writeRESTXML(w, buildDeleteDistributionResponse(id))
}

func (h *Handler) serveDeleteOriginAccessControl(w http.ResponseWriter, r *http.Request, id string) {
	if err := h.deleteOriginAccessControl(r.Context(), id); err != nil {
		writeRESTErrorFromErr(w, err)
		return
	}
	writeRESTXML(w, buildDeleteOACResponse())
}

func (h *Handler) serveListDistributions(w http.ResponseWriter, r *http.Request) {
	dists, err := h.listDistributions(r.Context())
	if err != nil {
		writeRESTErrorFromErr(w, err)
		return
	}
	writeRESTXML(w, buildListDistributionsResponse(dists))
}

func buildCreateOACResponse(oac *state.StoredCloudFrontOAC) []byte {
	return []byte(fmt.Sprintf(`<OriginAccessControl xmlns="%s"><Id>%s</Id><OriginAccessControlConfig><Name>%s</Name><Description>%s</Description><OriginAccessControlOriginType>%s</OriginAccessControlOriginType><SigningBehavior>%s</SigningBehavior><SigningProtocol>%s</SigningProtocol></OriginAccessControlConfig></OriginAccessControl>`,
		cfXMLNS, xmlEscape(oac.ID), xmlEscape(oac.Name), xmlEscape(oac.Description), xmlEscape(oac.OriginType), xmlEscape(oac.SigningBehavior), xmlEscape(oac.SigningProtocol)))
}

func buildGetOACResponse(oac *state.StoredCloudFrontOAC) []byte {
	return buildCreateOACResponse(oac)
}

func buildGetDistributionConfigResponse(dist *state.StoredCloudFrontDistribution) []byte {
	var b strings.Builder
	b.WriteString(`<DistributionConfig xmlns="`)
	b.WriteString(cfXMLNS)
	b.WriteString(`">`)
	writeDistributionConfigXML(&b, dist.ConfigJSON)
	b.WriteString(`</DistributionConfig>`)
	return []byte(b.String())
}

func buildUpdateDistributionResponse(dist *state.StoredCloudFrontDistribution) []byte {
	var b strings.Builder
	b.WriteString(`<Distribution xmlns="`)
	b.WriteString(cfXMLNS)
	b.WriteString(`">`)
	writeDistributionSummary(&b, dist)
	b.WriteString(`<DistributionConfig>`)
	writeDistributionConfigXML(&b, dist.ConfigJSON)
	b.WriteString(`</DistributionConfig>`)
	b.WriteString(`</Distribution>`)
	return []byte(b.String())
}

func buildDeleteDistributionResponse(id string) []byte {
	return []byte(fmt.Sprintf(`<DeleteDistributionResult xmlns="%s"><Id>%s</Id></DeleteDistributionResult>`, cfXMLNS, xmlEscape(id)))
}

func buildDeleteOACResponse() []byte {
	return []byte(fmt.Sprintf(`<DeleteOriginAccessControlResult xmlns="%s"/>`, cfXMLNS))
}

func buildCreateDistributionResponse(dist *state.StoredCloudFrontDistribution) []byte {
	var b strings.Builder
	b.WriteString(`<Distribution xmlns="`)
	b.WriteString(cfXMLNS)
	b.WriteString(`">`)
	writeDistributionSummary(&b, dist)
	b.WriteString(`<DistributionConfig>`)
	writeDistributionConfigXML(&b, dist.ConfigJSON)
	b.WriteString(`</DistributionConfig>`)
	b.WriteString(`</Distribution>`)
	return []byte(b.String())
}

func buildGetDistributionResponse(dist *state.StoredCloudFrontDistribution) []byte {
	return buildCreateDistributionResponse(dist)
}

func buildListDistributionsResponse(dists []state.StoredCloudFrontDistribution) []byte {
	var b strings.Builder
	b.WriteString(`<DistributionList xmlns="`)
	b.WriteString(cfXMLNS)
	b.WriteString(`"><Quantity>`)
	b.WriteString(fmt.Sprint(len(dists)))
	b.WriteString(`</Quantity><Items>`)
	for i := range dists {
		b.WriteString(`<DistributionSummary>`)
		writeDistributionSummary(&b, &dists[i])
		b.WriteString(`</DistributionSummary>`)
	}
	b.WriteString(`</Items></DistributionList>`)
	return []byte(b.String())
}

func writeDistributionSummary(b *strings.Builder, dist *state.StoredCloudFrontDistribution) {
	writeElem(b, "Id", dist.ID)
	writeElem(b, "ARN", dist.ARN)
	writeElem(b, "Status", dist.Status)
	writeElem(b, "DomainName", dist.DomainName)
	writeElem(b, "HostedZoneId", cloudFrontHostedZoneID)
	writeElem(b, "LastModifiedTime", dist.LastModifiedTime)
}

func writeDistributionConfigXML(b *strings.Builder, configJSON string) {
	var cfg distributionConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return
	}
	writeElem(b, "CallerReference", cfg.CallerReference)
	writeElem(b, "Comment", cfg.Comment)
	writeElem(b, "DefaultRootObject", cfg.DefaultRootObject)
	writeElem(b, "Enabled", cfg.Enabled)
	writeElem(b, "IsIPV6Enabled", cfg.IsIPV6Enabled)
	writeElem(b, "PriceClass", cfg.PriceClass)
	writeOriginsXML(b, cfg.Origins)
	writeEmptyQuantityBlock(b, "CacheBehaviors")
	writeEmptyQuantityBlock(b, "OriginGroups")
	writeDefaultCacheBehaviorXML(b, cfg.DefaultCacheBehavior)
	writeAliasesXML(b, cfg.Aliases)
	writeViewerCertificateXML(b, cfg.ViewerCertificate)
	writeRestrictionsXML(b, cfg.Restrictions)
	writeCustomErrorResponsesXML(b, cfg.CustomErrorResponses)
}

func writeOriginsXML(b *strings.Builder, origins originsXML) {
	b.WriteString(`<Origins><Quantity>`)
	b.WriteString(fmt.Sprint(len(origins.Items)))
	b.WriteString(`</Quantity><Items>`)
	for _, origin := range origins.Items {
		b.WriteString(`<Origin>`)
		writeElem(b, "Id", origin.Id)
		writeElem(b, "DomainName", origin.DomainName)
		writeElem(b, "OriginAccessControlId", origin.OriginAccessControlId)
		b.WriteString(`</Origin>`)
	}
	b.WriteString(`</Items></Origins>`)
}

func normalizeDefaultCacheBehavior(behavior *defaultCacheBehaviorXML) {
	if behavior == nil {
		return
	}
	if len(behavior.CachedMethods.Items) > 0 && behavior.AllowedMethods.CachedMethods == nil {
		behavior.AllowedMethods.CachedMethods = &struct {
			Quantity int      `xml:"Quantity"`
			Items    []string `xml:"Items>Method"`
		}{
			Quantity: behavior.CachedMethods.Quantity,
			Items:    behavior.CachedMethods.Items,
		}
	}
	if len(behavior.AllowedMethods.Items) == 0 && behavior.CachePolicyId != "" {
		behavior.AllowedMethods = methodsXML{
			Quantity: 3,
			Items:    []string{"GET", "HEAD", "OPTIONS"},
			CachedMethods: &struct {
				Quantity int      `xml:"Quantity"`
				Items    []string `xml:"Items>Method"`
			}{Quantity: 2, Items: []string{"GET", "HEAD"}},
		}
		return
	}
	if len(behavior.AllowedMethods.Items) > 0 && behavior.AllowedMethods.CachedMethods == nil {
		cachedItems := behavior.CachedMethods.Items
		if len(cachedItems) == 0 {
			cachedItems = []string{"GET", "HEAD"}
		}
		behavior.AllowedMethods.CachedMethods = &struct {
			Quantity int      `xml:"Quantity"`
			Items    []string `xml:"Items>Method"`
		}{Quantity: len(cachedItems), Items: cachedItems}
	}
}

func writeDefaultCacheBehaviorXML(b *strings.Builder, behavior defaultCacheBehaviorXML) {
	normalized := behavior
	normalizeDefaultCacheBehavior(&normalized)
	b.WriteString(`<DefaultCacheBehavior>`)
	writeElem(b, "TargetOriginId", normalized.TargetOriginId)
	writeElem(b, "ViewerProtocolPolicy", normalized.ViewerProtocolPolicy)
	writeElem(b, "Compress", normalized.Compress)
	writeElem(b, "CachePolicyId", normalized.CachePolicyId)
	writeAllowedMethodsXML(b, normalized.AllowedMethods, normalized.CachedMethods)
	if normalized.ForwardedValues != nil {
		b.WriteString(`<ForwardedValues>`)
		writeElem(b, "QueryString", normalized.ForwardedValues.QueryString)
		b.WriteString(`<Cookies>`)
		writeElem(b, "Forward", normalized.ForwardedValues.Cookies.Forward)
		b.WriteString(`</Cookies></ForwardedValues>`)
	}
	writeEmptyQuantityBlock(b, "FunctionAssociations")
	writeEmptyQuantityBlock(b, "LambdaFunctionAssociations")
	writeEmptyTrustedSignersXML(b)
	writeEmptyTrustedKeyGroupsXML(b)
	b.WriteString(`</DefaultCacheBehavior>`)
}

func writeEmptyTrustedSignersXML(b *strings.Builder) {
	b.WriteString(`<TrustedSigners><Enabled>false</Enabled><Quantity>0</Quantity></TrustedSigners>`)
}

func writeEmptyTrustedKeyGroupsXML(b *strings.Builder) {
	b.WriteString(`<TrustedKeyGroups><Enabled>false</Enabled><Quantity>0</Quantity></TrustedKeyGroups>`)
}

func writeAllowedMethodsXML(b *strings.Builder, allowed methodsXML, cached methodsXML) {
	if len(allowed.Items) == 0 {
		return
	}
	b.WriteString(`<AllowedMethods><Quantity>`)
	b.WriteString(fmt.Sprint(len(allowed.Items)))
	b.WriteString(`</Quantity><Items>`)
	for _, method := range allowed.Items {
		writeElem(b, "Method", method)
	}
	b.WriteString(`</Items>`)
	cachedItems := cached.Items
	if len(cachedItems) == 0 && allowed.CachedMethods != nil {
		cachedItems = allowed.CachedMethods.Items
	}
	if len(cachedItems) > 0 {
		b.WriteString(`<CachedMethods><Quantity>`)
		b.WriteString(fmt.Sprint(len(cachedItems)))
		b.WriteString(`</Quantity><Items>`)
		for _, method := range cachedItems {
			writeElem(b, "Method", method)
		}
		b.WriteString(`</Items></CachedMethods>`)
	}
	b.WriteString(`</AllowedMethods>`)
}

func writeEmptyQuantityBlock(b *strings.Builder, name string) {
	b.WriteString(`<`)
	b.WriteString(name)
	b.WriteString(`><Quantity>0</Quantity></`)
	b.WriteString(name)
	b.WriteString(`>`)
}

func writeAliasesXML(b *strings.Builder, aliases aliasesXML) {
	if len(aliases.Items) == 0 {
		b.WriteString(`<Aliases><Quantity>0</Quantity></Aliases>`)
		return
	}
	b.WriteString(`<Aliases><Quantity>`)
	b.WriteString(fmt.Sprint(len(aliases.Items)))
	b.WriteString(`</Quantity><Items>`)
	for _, alias := range aliases.Items {
		writeElem(b, "CNAME", alias)
	}
	b.WriteString(`</Items></Aliases>`)
}

func writeViewerCertificateXML(b *strings.Builder, cert viewerCertificateXML) {
	b.WriteString(`<ViewerCertificate>`)
	writeElem(b, "CloudFrontDefaultCertificate", cert.CloudFrontDefaultCertificate)
	writeElem(b, "ACMCertificateArn", cert.ACMCertificateArn)
	writeElem(b, "SSLSupportMethod", cert.SSLSupportMethod)
	writeElem(b, "MinimumProtocolVersion", cert.MinimumProtocolVersion)
	b.WriteString(`</ViewerCertificate>`)
}

func writeRestrictionsXML(b *strings.Builder, restrictions restrictionsXML) {
	if restrictions.GeoRestriction.RestrictionType == "" {
		return
	}
	qty := restrictions.GeoRestriction.Quantity
	b.WriteString(`<Restrictions><GeoRestriction><RestrictionType>`)
	b.WriteString(xmlEscape(restrictions.GeoRestriction.RestrictionType))
	b.WriteString(`</RestrictionType><Quantity>`)
	b.WriteString(fmt.Sprint(qty))
	b.WriteString(`</Quantity></GeoRestriction></Restrictions>`)
}

func writeCustomErrorResponsesXML(b *strings.Builder, responses customErrorResponsesXML) {
	if len(responses.Items) == 0 {
		return
	}
	b.WriteString(`<CustomErrorResponses><Quantity>`)
	b.WriteString(fmt.Sprint(len(responses.Items)))
	b.WriteString(`</Quantity><Items>`)
	for _, item := range responses.Items {
		b.WriteString(`<CustomErrorResponse>`)
		writeElem(b, "ErrorCode", fmt.Sprint(item.ErrorCode))
		writeElem(b, "ResponseCode", item.ResponseCode)
		writeElem(b, "ResponsePagePath", item.ResponsePagePath)
		writeElem(b, "ErrorCachingMinTTL", item.ErrorCachingMinTTL)
		b.WriteString(`</CustomErrorResponse>`)
	}
	b.WriteString(`</Items></CustomErrorResponses>`)
}

func writeElem(b *strings.Builder, name, value string) {
	if value == "" {
		return
	}
	b.WriteString(`<`)
	b.WriteString(name)
	b.WriteString(`>`)
	b.WriteString(xmlEscape(value))
	b.WriteString(`</`)
	b.WriteString(name)
	b.WriteString(`>`)
}

func writeRESTXML(w http.ResponseWriter, payload []byte) {
	writeRESTXMLStatus(w, http.StatusOK, payload)
}

func writeRESTXMLStatus(w http.ResponseWriter, status int, payload []byte) {
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(payload)
}

func writeRESTError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `%s<ErrorResponse xmlns="%s"><Error><Code>%s</Code><Message>%s</Message></Error></ErrorResponse>`,
		xml.Header, cfXMLNS, xmlEscape(code), xmlEscape(message))
}

func writeRESTErrorFromErr(w http.ResponseWriter, err error) {
	apiErr := asAPIError(err)
	writeRESTError(w, apiErr.status, apiErr.code, apiErr.message)
}

func parseCreateDistributionBody(body []byte) (distributionConfig, []cloudFrontTag, error) {
	cfg, err := parseDistributionConfigBody(body)
	if err != nil {
		return cfg, nil, err
	}
	return cfg, parseTagsFromBody(body), nil
}

func parseDistributionConfigBody(body []byte) (distributionConfig, error) {
	var cfg distributionConfig
	if err := xml.Unmarshal(body, &cfg); err != nil {
		return cfg, err
	}
	if cfg.DefaultCacheBehavior.TargetOriginId != "" || len(cfg.Origins.Items) > 0 || cfg.CallerReference != "" {
		return cfg, nil
	}
	var wrapped struct {
		Config distributionConfig `xml:"DistributionConfig"`
	}
	if err := xml.Unmarshal(body, &wrapped); err != nil {
		return cfg, err
	}
	return wrapped.Config, nil
}

func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
