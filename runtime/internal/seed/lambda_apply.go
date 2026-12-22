package seed

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

func parseSQSQueueNameFromARN(arn string) (string, error) {
	if !strings.HasPrefix(arn, "arn:aws:sqs:") {
		return "", fmt.Errorf("invalid SQS ARN %q", arn)
	}
	parts := strings.Split(arn, ":")
	if len(parts) < 6 {
		return "", fmt.Errorf("invalid SQS ARN %q", arn)
	}
	return parts[len(parts)-1], nil
}

func lambdaFunctionArn(region, accountID, name string) string {
	return fmt.Sprintf("arn:aws:lambda:%s:%s:function:%s", region, accountID, name)
}

func seedRevisionID() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func applyLambda(ctx context.Context, store *state.SQLiteStore, fixture LambdaFixture, opts ApplyOptions) error {
	if len(fixture.Functions) == 0 {
		return nil
	}
	if err := store.EnsureLambdaLayout(ctx); err != nil {
		return fmt.Errorf("lambda layout: %w", err)
	}

	region := opts.Region
	if region == "" {
		region = "us-east-1"
	}
	accountID := opts.AccountID
	if accountID == "" {
		accountID = defaultAccountID
	}

	for i, fn := range fixture.Functions {
		if fn.Name == "" {
			return fmt.Errorf("lambda.functions[%d].name is required", i)
		}
		if fn.HandlerSource == "" {
			return fmt.Errorf("lambda.functions[%d].handlerSource is required", i)
		}
		zipBytes, err := zipNodeSource(fn.HandlerSource)
		if err != nil {
			return fmt.Errorf("lambda.functions[%d] %q: %w", i, fn.Name, err)
		}

		zipDir := filepath.Join(store.LambdaDataDir(), fn.Name)
		if err := os.MkdirAll(zipDir, 0o755); err != nil {
			return fmt.Errorf("lambda.functions[%d] %q mkdir: %w", i, fn.Name, err)
		}
		if err := os.WriteFile(filepath.Join(zipDir, "code.zip"), zipBytes, 0o644); err != nil {
			return fmt.Errorf("lambda.functions[%d] %q write zip: %w", i, fn.Name, err)
		}

		sum := sha256.Sum256(zipBytes)
		runtime := fn.Runtime
		if runtime == "" {
			runtime = "nodejs20.x"
		}
		handler := fn.Handler
		if handler == "" {
			handler = "index.handler"
		}
		role := fn.Role
		if role == "" {
			role = fmt.Sprintf("arn:aws:iam::%s:role/demo", accountID)
		}
		timeout := fn.Timeout
		if timeout <= 0 {
			timeout = 10
		}
		memorySize := fn.MemorySize
		if memorySize <= 0 {
			memorySize = 128
		}

		lf := state.LambdaFunction{
			FunctionName: fn.Name,
			FunctionArn:  lambdaFunctionArn(region, accountID, fn.Name),
			Runtime:      runtime,
			Handler:      handler,
			Role:         role,
			Description:  fn.Description,
			CodeSize:     int64(len(zipBytes)),
			CodeSha256:   base64.StdEncoding.EncodeToString(sum[:]),
			Timeout:      timeout,
			MemorySize:   memorySize,
			Environment:  fn.Environment,
			State:        "Active",
			RevisionID:   seedRevisionID(),
			LastModified: time.Now().UTC(),
		}
		if err := store.CreateFunction(ctx, lf); err != nil {
			return fmt.Errorf("lambda.functions[%d] %q: %w", i, fn.Name, err)
		}
	}

	return nil
}

func applyLambdaEventSourceMappings(ctx context.Context, store *state.SQLiteStore, mappings []LambdaESMFixture) error {
	if len(mappings) == 0 {
		return nil
	}
	if err := store.EnsureLambdaLayout(ctx); err != nil {
		return fmt.Errorf("lambda layout: %w", err)
	}

	for i, esm := range mappings {
		if esm.UUID == "" {
			return fmt.Errorf("lambda.eventSourceMappings[%d].uuid is required", i)
		}
		if esm.FunctionName == "" || esm.EventSourceArn == "" {
			return fmt.Errorf("lambda.eventSourceMappings[%d]: functionName and eventSourceArn are required", i)
		}
		queueName, err := parseSQSQueueNameFromARN(esm.EventSourceArn)
		if err != nil {
			return fmt.Errorf("lambda.eventSourceMappings[%d]: %w", i, err)
		}
		exists, err := store.QueueExists(ctx, queueName)
		if err != nil {
			return fmt.Errorf("lambda.eventSourceMappings[%d] queue check: %w", i, err)
		}
		if !exists {
			return fmt.Errorf("lambda.eventSourceMappings[%d]: SQS queue %q does not exist", i, queueName)
		}
		if _, err := store.GetFunction(ctx, esm.FunctionName); err != nil {
			return fmt.Errorf("lambda.eventSourceMappings[%d] function %q: %w", i, esm.FunctionName, err)
		}

		batchSize := esm.BatchSize
		if batchSize <= 0 {
			batchSize = 10
		}
		enabled := true
		if esm.Enabled != nil {
			enabled = *esm.Enabled
		}
		stateStr := "Enabled"
		if !enabled {
			stateStr = "Disabled"
		}

		m := state.EventSourceMapping{
			UUID:           esm.UUID,
			FunctionName:   esm.FunctionName,
			EventSourceArn: esm.EventSourceArn,
			BatchSize:      batchSize,
			Enabled:        enabled,
			State:          stateStr,
			LastModified:   time.Now().UTC(),
		}
		if err := store.CreateEventSourceMapping(ctx, m); err != nil {
			return fmt.Errorf("lambda.eventSourceMappings[%d]: %w", i, err)
		}
	}

	return nil
}
