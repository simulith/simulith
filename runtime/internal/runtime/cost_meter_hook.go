package runtime

import (
	"context"

	"github.com/simulith/simulith/runtime/internal/services/costexplorer"
	"github.com/simulith/simulith/runtime/internal/state"
)

const lambdaDefaultMemoryMB = 128

func lambdaDefaultMemoryMBFromStore(ctx context.Context, store state.LambdaStore, path string) int {
	if store == nil {
		return lambdaDefaultMemoryMB
	}
	name := costexplorer.LambdaInvokeFunctionName(path)
	if name == "" {
		return lambdaDefaultMemoryMB
	}
	fn, err := store.GetFunction(ctx, name)
	if err != nil || fn.MemorySize <= 0 {
		return lambdaDefaultMemoryMB
	}
	return fn.MemorySize
}
