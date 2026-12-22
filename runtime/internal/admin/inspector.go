package admin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/simulith/simulith/runtime/internal/protocol/sigv4"
)

const (
	defaultRecorderCapacity = 200
	maxBodyCaptureBytes     = 16 * 1024 // 16 KiB
)

var xmlErrorRegex = regexp.MustCompile(`(?s)<(?:Error|error)>.*?<(?:Code|code)>([^<]+)</(?:Code|code)>.*?<(?:Message|message)>([^<]+)</(?:Message|message)>`)

// InspectorRequest holds captured diagnostic details for a single HTTP call.
type InspectorRequest struct {
	ID           string            `json:"id"`
	Timestamp    string            `json:"timestamp"`
	Method       string            `json:"method"`
	Path         string            `json:"path"`
	Service      string            `json:"service"`
	Action       string            `json:"action"`
	StatusCode   int               `json:"statusCode"`
	DurationMs   int64             `json:"durationMs"`
	ClientIP     string            `json:"clientIp,omitempty"`
	Headers      map[string]string `json:"headers,omitempty"`
	RequestBody  string            `json:"requestBody,omitempty"`
	ResponseBody string            `json:"responseBody,omitempty"`
	Error        string            `json:"error,omitempty"`
	Warnings     []string          `json:"warnings,omitempty"`
}

// InspectorResponse is the payload for GET /_simulith/v1/inspector/requests.
type InspectorResponse struct {
	Status        string              `json:"status"`
	Requests      []*InspectorRequest `json:"requests"`
	TotalRecorded int                 `json:"totalRecorded"`
	ErrorCount    int                 `json:"errorCount"`
}

// RecordedHook is called after each recorded request (e.g. cost metering).
type RecordedHook func(entry *InspectorRequest)

// Recorder maintains an in-memory ring buffer of recent incoming requests.
type Recorder struct {
	mu       sync.RWMutex
	capacity int
	entries  []*InspectorRequest
	seq      uint64
	onRecorded RecordedHook
}

// SetRecordedHook registers an optional post-record callback.
func (r *Recorder) SetRecordedHook(h RecordedHook) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onRecorded = h
}

// NewRecorder returns a new thread-safe in-memory recorder.
func NewRecorder(capacity int) *Recorder {
	if capacity <= 0 {
		capacity = defaultRecorderCapacity
	}
	return &Recorder{
		capacity: capacity,
		entries:  make([]*InspectorRequest, 0, capacity),
	}
}

// Record prepends a request entry, maintaining the buffer within its capacity.
func (r *Recorder) Record(entry *InspectorRequest) {
	if r == nil || entry == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	if entry.ID == "" {
		idNum := atomic.AddUint64(&r.seq, 1)
		entry.ID = fmt.Sprintf("req-%d-%d", time.Now().UnixNano(), idNum)
	}

	// Prepend entry so newest is at index 0.
	r.entries = append([]*InspectorRequest{entry}, r.entries...)
	if len(r.entries) > r.capacity {
		r.entries = r.entries[:r.capacity]
	}
}

// List returns filtered recorded requests, total count in buffer, and total errors in buffer.
func (r *Recorder) List(limit int, serviceFilter, statusFilter, searchFilter string) ([]*InspectorRequest, int, int) {
	if r == nil {
		return nil, 0, 0
	}
	r.mu.RLock()
	defer r.mu.RUnlock()

	total := len(r.entries)
	totalErrors := 0
	for _, req := range r.entries {
		if req.StatusCode >= 400 {
			totalErrors++
		}
	}

	if limit <= 0 || limit > r.capacity {
		limit = 50
	}

	serviceFilter = strings.TrimSpace(strings.ToLower(serviceFilter))
	statusFilter = strings.TrimSpace(strings.ToLower(statusFilter))
	searchFilter = strings.TrimSpace(strings.ToLower(searchFilter))

	var matched []*InspectorRequest
	for _, req := range r.entries {
		// Service filter
		if serviceFilter != "" && serviceFilter != "all" {
			if strings.ToLower(req.Service) != serviceFilter {
				continue
			}
		}

		// Status filter
		if statusFilter != "" && statusFilter != "all" {
			switch statusFilter {
			case "errors":
				if req.StatusCode < 400 {
					continue
				}
			case "2xx":
				if req.StatusCode < 200 || req.StatusCode >= 300 {
					continue
				}
			case "4xx":
				if req.StatusCode < 400 || req.StatusCode >= 500 {
					continue
				}
			case "5xx":
				if req.StatusCode < 500 {
					continue
				}
			}
		}

		// Search filter
		if searchFilter != "" {
			actionMatch := strings.Contains(strings.ToLower(req.Action), searchFilter)
			pathMatch := strings.Contains(strings.ToLower(req.Path), searchFilter)
			serviceMatch := strings.Contains(strings.ToLower(req.Service), searchFilter)
			errorMatch := strings.Contains(strings.ToLower(req.Error), searchFilter)
			bodyMatch := strings.Contains(strings.ToLower(req.RequestBody), searchFilter)
			if !actionMatch && !pathMatch && !serviceMatch && !errorMatch && !bodyMatch {
				continue
			}
		}

		matched = append(matched, req)
		if len(matched) >= limit {
			break
		}
	}

	return matched, total, totalErrors
}

// Clear flushes all recorded requests.
func (r *Recorder) Clear() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = make([]*InspectorRequest, 0, r.capacity)
}

// Wrap returns an http.Handler that intercepts requests and records diagnostics.
func (r *Recorder) Wrap(next http.Handler) http.Handler {
	if r == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		// Do not record internal health polls or inspector endpoints
		if isIgnoredPath(req.URL.Path) {
			next.ServeHTTP(w, req)
			return
		}

		start := time.Now()
		reqBody := captureRequestBody(req)

		service, action := DetectServiceAndAction(req, reqBody)
		warnings := DetectWarnings(service, action, reqBody)

		recWriter := &recordResponseWriter{
			ResponseWriter: w,
			maxBytes:       maxBodyCaptureBytes,
		}

		next.ServeHTTP(recWriter, req)

		duration := time.Since(start).Milliseconds()
		statusCode := recWriter.status
		if statusCode == 0 {
			statusCode = http.StatusOK
		}

		respBody := recWriter.buf.Bytes()
		errDetail := ""
		if statusCode >= 400 {
			errDetail = ExtractError(statusCode, respBody)
		}

		entry := &InspectorRequest{
			Timestamp:    start.UTC().Format(time.RFC3339Nano),
			Method:       req.Method,
			Path:         req.URL.Path,
			Service:      service,
			Action:       action,
			StatusCode:   statusCode,
			DurationMs:   duration,
			ClientIP:     extractClientIP(req),
			Headers:      sanitizeHeaders(req.Header),
			RequestBody:  safeStringTruncate(reqBody, maxBodyCaptureBytes),
			ResponseBody: safeStringTruncate(respBody, maxBodyCaptureBytes),
			Error:        errDetail,
			Warnings:     warnings,
		}

		r.Record(entry)
		var hook RecordedHook
		r.mu.RLock()
		hook = r.onRecorded
		r.mu.RUnlock()
		if hook != nil {
			hook(entry)
		}
	})
}

func isIgnoredPath(path string) bool {
	return path == "/health" ||
		strings.HasPrefix(path, "/_simulith/v1/inspector")
}

func extractClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func sanitizeHeaders(h http.Header) map[string]string {
	out := make(map[string]string)
	for k, vv := range h {
		if len(vv) == 0 {
			continue
		}
		val := strings.Join(vv, ", ")
		lower := strings.ToLower(k)
		if lower == "authorization" {
			if strings.HasPrefix(val, "AWS4-HMAC-SHA256") {
				parts := strings.Split(val, "Signature=")
				if len(parts) == 2 {
					val = parts[0] + "Signature=[REDACTED]"
				}
			} else {
				val = "[REDACTED]"
			}
		} else if lower == "x-amz-security-token" || lower == "cookie" {
			val = "[REDACTED]"
		}
		out[k] = val
	}
	return out
}

func captureRequestBody(r *http.Request) []byte {
	if r.Body == nil {
		return nil
	}
	var buf bytes.Buffer
	r.Body = struct {
		io.Reader
		io.Closer
	}{
		Reader: io.TeeReader(r.Body, &buf),
		Closer: r.Body,
	}

	// Read ahead up to maxBodyCaptureBytes to inspect without draining entire large streaming upload
	peekBuf := make([]byte, maxBodyCaptureBytes)
	n, _ := io.ReadFull(r.Body, peekBuf)
	captured := peekBuf[:n]

	// Re-construct body reader so downstream handlers see full body seamlessly
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(captured), r.Body))
	return captured
}

type recordResponseWriter struct {
	http.ResponseWriter
	status   int
	buf      bytes.Buffer
	maxBytes int
}

func (rw *recordResponseWriter) WriteHeader(code int) {
	if rw.status == 0 {
		rw.status = code
	}
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *recordResponseWriter) Write(b []byte) (int, error) {
	if rw.status == 0 {
		rw.status = http.StatusOK
	}
	if rw.buf.Len() < rw.maxBytes {
		remaining := rw.maxBytes - rw.buf.Len()
		if len(b) > remaining {
			rw.buf.Write(b[:remaining])
		} else {
			rw.buf.Write(b)
		}
	}
	return rw.ResponseWriter.Write(b)
}

func (rw *recordResponseWriter) Flush() {
	if f, ok := rw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// DetectServiceAndAction deduces the AWS service and specific action name.
func DetectServiceAndAction(r *http.Request, reqBody []byte) (string, string) {
	var service string
	var action string

	// 1. SigV4 header
	if svc, ok := sigv4.ServiceFromAuthorization(r); ok && svc != "" {
		service = svc
	}

	// 2. X-Amz-Target (AWS JSON 1.0 / 1.1)
	target := strings.TrimSpace(r.Header.Get("X-Amz-Target"))
	if target != "" {
		parts := strings.Split(target, ".")
		if len(parts) >= 2 {
			action = parts[len(parts)-1]
			if service == "" {
				service = normalizeTargetPrefix(parts[0])
			}
		} else {
			action = target
		}
	}

	// 3. Query or Form Action
	if action == "" {
		if qAction := r.URL.Query().Get("Action"); qAction != "" {
			action = qAction
		} else if len(reqBody) > 0 && strings.Contains(string(reqBody), "Action=") {
			action = parseFormAction(string(reqBody))
		}
	}

	// 4. REST Path routing
	path := r.URL.Path
	if strings.HasPrefix(path, "/_simulith/v1/") {
		service = "admin"
		action = strings.TrimPrefix(path, "/_simulith/v1/")
		return service, action
	}

	if service == "" {
		if strings.HasPrefix(path, "/2015-03-31/") {
			service = "lambda"
			action = inferLambdaAction(r.Method, path)
		} else if strings.HasPrefix(path, "/2013-04-01/") {
			service = "route53"
			action = inferRoute53Action(r.Method, path)
		} else if strings.HasPrefix(path, "/2020-05-31/") {
			service = "cloudfront"
			action = inferCloudFrontAction(r.Method, path)
		} else if strings.HasPrefix(path, "/restapis") {
			service = "apigateway"
			action = inferApiGatewayAction(r.Method, path)
		} else if strings.HasSuffix(path, "/.well-known/jwks.json") {
			service = "cognito-idp"
			action = "GetJWKS"
		} else if isS3Request(r) {
			service = "s3"
			action = inferS3Action(r.Method, path, r.URL.RawQuery)
		}
	}

	if service == "" {
		if action != "" {
			service = inferServiceFromAction(action)
		} else {
			service = "unknown"
		}
	}

	if action == "" {
		action = fmt.Sprintf("%s %s", r.Method, path)
	}

	return service, action
}

func normalizeTargetPrefix(prefix string) string {
	lower := strings.ToLower(prefix)
	switch {
	case strings.Contains(lower, "dynamodb"):
		return "dynamodb"
	case strings.Contains(lower, "ssm"):
		return "ssm"
	case strings.Contains(lower, "secretsmanager"):
		return "secretsmanager"
	case strings.Contains(lower, "kms") || strings.Contains(lower, "trent"):
		return "kms"
	case strings.Contains(lower, "cognito"):
		return "cognito-idp"
	case strings.Contains(lower, "events") || strings.Contains(lower, "eventbridge"):
		return "eventbridge"
	case strings.Contains(lower, "logs"):
		return "cloudwatch-logs"
	case strings.Contains(lower, "monitoring") || strings.Contains(lower, "granite"):
		return "cloudwatch"
	case strings.Contains(lower, "securitytoken"):
		return "sts"
	case strings.Contains(lower, "ec2"):
		return "ec2"
	default:
		return strings.ToLower(prefix)
	}
}

func inferServiceFromAction(action string) string {
	switch {
	case strings.Contains(action, "Queue") || strings.Contains(action, "Message"):
		return "sqs"
	case strings.Contains(action, "Topic") || strings.Contains(action, "Subscription") || action == "Publish":
		return "sns"
	case strings.Contains(action, "Email") || strings.Contains(action, "Identity") || strings.Contains(action, "Template"):
		return "ses"
	case strings.Contains(action, "Stack") || strings.Contains(action, "ChangeSet") || strings.Contains(action, "TemplateSummary"):
		return "cloudformation"
	case strings.Contains(action, "DBInstance") || strings.Contains(action, "DBSubnet") || strings.Contains(action, "DBProxy"):
		return "rds"
	case strings.Contains(action, "Role") || strings.Contains(action, "Policy") || strings.Contains(action, "User"):
		return "iam"
	case strings.Contains(action, "Alarm") || strings.Contains(action, "Metric"):
		return "cloudwatch"
	case strings.Contains(action, "Vpc") || strings.Contains(action, "Subnet") || strings.Contains(action, "SecurityGroup"):
		return "ec2"
	default:
		return "unknown"
	}
}

func isS3Request(r *http.Request) bool {
	if r.Method == http.MethodPut || r.Method == http.MethodGet || r.Method == http.MethodDelete || r.Method == http.MethodHead {
		return true
	}
	return false
}

func inferS3Action(method, path, query string) string {
	clean := strings.Trim(path, "/")
	if clean == "" {
		if method == http.MethodGet {
			return "ListBuckets"
		}
		return method + " /"
	}
	parts := strings.Split(clean, "/")
	if len(parts) == 1 {
		// Bucket operation
		switch method {
		case http.MethodPut:
			return "CreateBucket"
		case http.MethodDelete:
			return "DeleteBucket"
		case http.MethodGet:
			if strings.Contains(query, "list-type=2") {
				return "ListObjectsV2"
			}
			return "ListObjects"
		case http.MethodHead:
			return "HeadBucket"
		}
	} else {
		// Object operation
		switch method {
		case http.MethodGet:
			return "GetObject"
		case http.MethodPut:
			if strings.Contains(query, "uploadId=") {
				return "UploadPart"
			}
			return "PutObject"
		case http.MethodDelete:
			return "DeleteObject"
		case http.MethodHead:
			return "HeadObject"
		case http.MethodPost:
			if strings.Contains(query, "uploads") {
				return "CreateMultipartUpload"
			}
			if strings.Contains(query, "uploadId=") {
				return "CompleteMultipartUpload"
			}
		}
	}
	return method + " " + path
}

func inferLambdaAction(method, path string) string {
	if strings.Contains(path, "/invocations") {
		return "Invoke"
	}
	if strings.Contains(path, "/functions") {
		switch method {
		case http.MethodPost:
			return "CreateFunction"
		case http.MethodGet:
			return "GetFunction"
		case http.MethodDelete:
			return "DeleteFunction"
		case http.MethodPut:
			return "UpdateFunctionCode"
		}
	}
	if strings.Contains(path, "/event-source-mappings") {
		switch method {
		case http.MethodGet:
			return "ListEventSourceMappings"
		case http.MethodPost:
			return "CreateEventSourceMapping"
		case http.MethodDelete:
			return "DeleteEventSourceMapping"
		}
	}
	return method + " Lambda"
}

func inferRoute53Action(method, path string) string {
	if strings.Contains(path, "/hostedzone") {
		if strings.Contains(path, "/rrset") {
			return "ChangeResourceRecordSets"
		}
		switch method {
		case http.MethodPost:
			return "CreateHostedZone"
		case http.MethodGet:
			return "GetHostedZone"
		case http.MethodDelete:
			return "DeleteHostedZone"
		}
	}
	return method + " Route53"
}

func inferCloudFrontAction(method, path string) string {
	if strings.Contains(path, "/distribution") {
		switch method {
		case http.MethodPost:
			return "CreateDistribution"
		case http.MethodGet:
			return "GetDistribution"
		case http.MethodDelete:
			return "DeleteDistribution"
		}
	}
	return method + " CloudFront"
}

func inferApiGatewayAction(method, path string) string {
	switch method {
	case http.MethodGet:
		return "GetRestApis"
	case http.MethodPost:
		return "CreateRestApi"
	case http.MethodDelete:
		return "DeleteRestApi"
	}
	return method + " ApiGateway"
}

func parseFormAction(body string) string {
	for _, kv := range strings.Split(body, "&") {
		pair := strings.SplitN(kv, "=", 2)
		if len(pair) == 2 && strings.EqualFold(pair[0], "Action") {
			return pair[1]
		}
	}
	return ""
}

// DetectWarnings identifies gracefully degraded (Postel's Law) or non-operational parameters.
func DetectWarnings(service, action string, reqBody []byte) []string {
	if len(reqBody) == 0 {
		return nil
	}
	var warnings []string
	bodyStr := string(reqBody)

	switch strings.ToLower(service) {
	case "dynamodb":
		if strings.Contains(bodyStr, `"TableClass"`) {
			warnings = append(warnings, "Parameter 'TableClass' is accepted as non-operational graceful degradation (Postel's Law)")
		}
		if strings.Contains(bodyStr, `"WarmThroughput"`) {
			warnings = append(warnings, "Parameter 'WarmThroughput' is accepted as non-operational graceful degradation")
		}
		if strings.Contains(bodyStr, `"OnDemandThroughput"`) {
			warnings = append(warnings, "Parameter 'OnDemandThroughput' is accepted as non-operational graceful degradation")
		}
		if strings.Contains(bodyStr, `"DeletionProtectionEnabled"`) {
			warnings = append(warnings, "Parameter 'DeletionProtectionEnabled' stored passively")
		}
	case "sqs":
		if strings.Contains(bodyStr, "SqsManagedSseEnabled") {
			warnings = append(warnings, "Attribute 'SqsManagedSseEnabled' is accepted as non-operational graceful degradation")
		}
		if strings.Contains(bodyStr, "KmsMasterKeyId") {
			warnings = append(warnings, "Attribute 'KmsMasterKeyId' is accepted as non-operational graceful degradation")
		}
		if strings.Contains(bodyStr, "Policy") {
			warnings = append(warnings, "Attribute 'Policy' stored passively")
		}
	case "ssm":
		if strings.Contains(bodyStr, `"Advanced"`) {
			warnings = append(warnings, "SSM Tier 'Advanced' accepted as standard local tier")
		}
	}

	return warnings
}

// ExtractError parses AWS JSON, Query XML, or standard HTTP error messages from response payloads.
func ExtractError(statusCode int, respBody []byte) string {
	if len(respBody) == 0 {
		return fmt.Sprintf("HTTP %d %s", statusCode, http.StatusText(statusCode))
	}

	// 1. Try JSON
	var j map[string]any
	if err := json.Unmarshal(respBody, &j); err == nil {
		errType := ""
		if t, ok := j["__type"].(string); ok && t != "" {
			parts := strings.Split(t, "#")
			errType = parts[len(parts)-1]
		} else if code, ok := j["code"].(string); ok && code != "" {
			errType = code
		} else if code, ok := j["Code"].(string); ok && code != "" {
			errType = code
		}

		errMsg := ""
		if m, ok := j["message"].(string); ok && m != "" {
			errMsg = m
		} else if m, ok := j["Message"].(string); ok && m != "" {
			errMsg = m
		}

		if errType != "" && errMsg != "" {
			return fmt.Sprintf("%s: %s", errType, errMsg)
		}
		if errType != "" {
			return errType
		}
		if errMsg != "" {
			return errMsg
		}
	}

	// 2. Try XML
	if matches := xmlErrorRegex.FindSubmatch(respBody); len(matches) == 3 {
		return fmt.Sprintf("%s: %s", string(matches[1]), string(matches[2]))
	}

	// 3. Fallback
	truncated := safeStringTruncate(respBody, 200)
	if truncated != "" {
		return truncated
	}
	return fmt.Sprintf("HTTP %d %s", statusCode, http.StatusText(statusCode))
}

func safeStringTruncate(b []byte, maxLen int) string {
	if len(b) == 0 {
		return ""
	}
	if len(b) <= maxLen {
		return string(b)
	}
	return string(b[:maxLen]) + " ... [truncated]"
}
