package cost

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/protocol/sigv4"
)

// postGetCostAndUsage calls Simulith ce:GetCostAndUsage with SigV4 test credentials.
func postGetCostAndUsage(ctx context.Context, endpoint, region string, body []byte) ([]byte, error) {
	endpoint = strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if endpoint == "" {
		endpoint = "http://127.0.0.1:4566"
	}
	if region == "" {
		region = "us-east-1"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "AWSInsightsIndexService.GetCostAndUsage")
	if err := sigv4.SignRequest(req, body, "test", "secret", region, "ce", time.Now().UTC()); err != nil {
		return nil, fmt.Errorf("sign request: %w", err)
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 400 {
		return nil, fmt.Errorf("GetCostAndUsage HTTP %d: %s", res.StatusCode, string(data))
	}
	return data, nil
}

type getCostAndUsageOutput struct {
	ResultsByTime []struct {
		Groups []struct {
			Metrics map[string]struct {
				Amount string `json:"Amount"`
			} `json:"Metrics"`
		} `json:"Groups"`
		Total map[string]struct {
			Amount string `json:"Amount"`
		} `json:"Total"`
	} `json:"ResultsByTime"`
}

func parseUsageQuantity(data []byte) (float64, error) {
	var out getCostAndUsageOutput
	if err := json.Unmarshal(data, &out); err != nil {
		return 0, err
	}
	var sum float64
	for _, slice := range out.ResultsByTime {
		for _, g := range slice.Groups {
			if v, ok := g.Metrics["UsageQuantity"]; ok {
				var q float64
				_, _ = fmt.Sscan(v.Amount, &q)
				sum += q
			}
		}
		if v, ok := slice.Total["UsageQuantity"]; ok {
			var q float64
			_, _ = fmt.Sscan(v.Amount, &q)
			sum += q
		}
	}
	return sum, nil
}
