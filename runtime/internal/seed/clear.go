package seed

import (
	"context"
	"fmt"

	"github.com/simulith/simulith/runtime/internal/services/ec2"
	"github.com/simulith/simulith/runtime/internal/services/rds"
	"github.com/simulith/simulith/runtime/internal/state"
)

// ClearOptions configures ClearTargets. Sidecars default to DockerSidecar when nil.
type ClearOptions struct {
	RDSSidecar rds.Sidecar
	EC2Sidecar ec2.Sidecar
}

// ClearTargets removes DynamoDB, SQS, SSM, S3, Lambda, API Gateway, Secrets Manager,
// EventBridge, CloudWatch Logs, Cognito, SES, EC2/VPC, RDS sidecars, and related rows before applying a fixture (same as ResetLocalState).
func ClearTargets(ctx context.Context, store *state.SQLiteStore, opts ClearOptions) error {
	if err := stopRDSSidecars(ctx, store, opts.RDSSidecar); err != nil {
		return fmt.Errorf("clear seed targets: %w", err)
	}
	if err := stopEC2Sidecars(ctx, store, opts.EC2Sidecar); err != nil {
		return fmt.Errorf("clear seed targets: %w", err)
	}
	if err := store.ResetLocalState(ctx); err != nil {
		return fmt.Errorf("clear seed targets: %w", err)
	}
	return nil
}
