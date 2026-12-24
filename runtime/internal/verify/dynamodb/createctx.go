package dynamodb

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

const createCallTimeout = 2 * time.Minute

func (env *env) createCallCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(env.ctx), createCallTimeout)
}

func (env *env) failIfScenarioCancelled() error {
	return env.ctx.Err()
}

func (env *env) appendCleanupFailed(label string) {
	if label == "" {
		return
	}
	for _, existing := range env.cleanupFailed {
		if existing == label {
			return
		}
	}
	env.cleanupFailed = append(env.cleanupFailed, label)
}

func (env *env) createTableCall(client *dynamodb.Client, table string, createFn func(context.Context) error) error {
	ctx, cancel := env.createCallCtx()
	defer cancel()
	if err := createFn(ctx); err != nil {
		return err
	}
	if client == env.sim {
		env.registerSimTable(table)
	} else if !env.skipAWS {
		env.registerAWSTable(table)
	}
	if err := env.failIfScenarioCancelled(); err != nil {
		if client == env.sim {
			env.cleanupSim(table)
		} else {
			env.cleanupAWS(table)
		}
		return err
	}
	return nil
}
