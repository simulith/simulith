package seed

import (
	"context"
	"fmt"

	"github.com/simulith/simulith/runtime/internal/services/ec2"
	"github.com/simulith/simulith/runtime/internal/state"
)

func stopEC2Sidecars(ctx context.Context, store *state.SQLiteStore, sidecar ec2.Sidecar) error {
	if sidecar == nil {
		sidecar = ec2.DockerSidecar{}
	}
	instances, err := store.ListEC2Instances(ctx, nil, nil, nil)
	if err != nil {
		return err
	}
	for _, inst := range instances {
		if inst.SidecarContainer == "" {
			continue
		}
		if err := sidecar.Stop(ctx, inst.SidecarContainer); err != nil {
			return fmt.Errorf("stop ec2 sidecar %s: %w", inst.InstanceID, err)
		}
	}
	return nil
}

func usesDockerEC2Sidecar(sidecar ec2.Sidecar) bool {
	if sidecar == nil {
		return true
	}
	_, ok := sidecar.(ec2.DockerSidecar)
	return ok
}