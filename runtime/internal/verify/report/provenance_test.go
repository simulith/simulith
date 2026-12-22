package report_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/internal/verify/report"
)

func TestMarshal_includesProvenanceForSmokeAndParity(t *testing.T) {
	t.Parallel()

	report.SetBuildMeta("v0.test", "abc123")

	for _, mode := range []report.Mode{report.ModeSmoke, report.ModeParity} {
		raw, err := report.Marshal(&report.CompatibilityReport{
			Version:   report.Version,
			Service:   "dynamodb",
			Mode:      mode,
			Timestamp: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC),
			Summary:   report.Summary{Total: 1, Passed: 1},
			Scenarios: []report.ScenarioRecord{{Name: "put-get-item", Passed: true}},
		})
		if err != nil {
			t.Fatalf("%s marshal: %v", mode, err)
		}
		var doc struct {
			Version    int `json:"version"`
			Provenance struct {
				SimulithVersion string `json:"simulithVersion"`
				SimulithCommit  string `json:"simulithCommit"`
				AWSSDK          string `json:"awsSDK"`
				AWSServiceSDK   string `json:"awsServiceSDK"`
				API             string `json:"api"`
				Models          string `json:"models"`
				ModelsCommit    string `json:"modelsCommit"`
			} `json:"provenance"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("%s unmarshal: %v", mode, err)
		}
		if doc.Version != 1 {
			t.Fatalf("%s version = %d", mode, doc.Version)
		}
		p := doc.Provenance
		if p.SimulithVersion != "v0.test" || p.SimulithCommit != "abc123" {
			t.Fatalf("%s build meta = %+v", mode, p)
		}
		if !strings.Contains(p.AWSSDK, "github.com/aws/aws-sdk-go-v2@") {
			t.Fatalf("%s awsSDK = %q", mode, p.AWSSDK)
		}
		if !strings.Contains(p.AWSServiceSDK, "service/dynamodb@") {
			t.Fatalf("%s awsServiceSDK = %q", mode, p.AWSServiceSDK)
		}
		if p.API != "DynamoDB 2012-08-10" {
			t.Fatalf("%s api = %q", mode, p.API)
		}
		if !strings.Contains(p.Models, "dynamodb-2012-08-10.json") || len(p.ModelsCommit) != 40 {
			t.Fatalf("%s models = %q commit = %q", mode, p.Models, p.ModelsCommit)
		}
	}
}

func TestResolveProvenance_sqsModelsAndCostWithoutAccount(t *testing.T) {
	t.Parallel()

	sqs := report.ResolveProvenance("sqs")
	if sqs.API != "SQS 2012-11-05" || sqs.ModelsCommit == "" {
		t.Fatalf("sqs provenance = %+v", sqs)
	}
	cost := report.ResolveProvenance("cost")
	if cost.API != "local cost estimate" || cost.AWSServiceSDK != "" || cost.ModelsCommit != "" {
		t.Fatalf("cost provenance = %+v", cost)
	}
	blob, err := json.Marshal(cost)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(blob), "account") {
		t.Fatalf("provenance must not invent an account field: %s", blob)
	}
}

func TestProvenanceSDKMatchesGoMod(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(filepath.Join("..", "..", "..", "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	text := string(data)
	p := report.ResolveProvenance("s3")
	want := goModVersion(text, "github.com/aws/aws-sdk-go-v2/service/s3")
	if !strings.Contains(p.AWSServiceSDK, "@"+want) {
		t.Fatalf("s3 sdk = %q, go.mod has %s", p.AWSServiceSDK, want)
	}
	core := report.ResolveProvenance("cost")
	coreWant := goModVersion(text, "github.com/aws/aws-sdk-go-v2")
	if !strings.Contains(core.AWSSDK, "@"+coreWant) {
		t.Fatalf("core sdk = %q, go.mod has %s", core.AWSSDK, coreWant)
	}
}

func goModVersion(text, module string) string {
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == module {
			return fields[1]
		}
	}
	return ""
}
