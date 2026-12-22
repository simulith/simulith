package seed

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/services/rds"
	"github.com/simulith/simulith/runtime/internal/state"
)

var dockerLookPath = exec.LookPath

func dockerAvailable() bool {
	_, err := dockerLookPath("docker")
	return err == nil
}

func usesDockerSidecar(sidecar rds.Sidecar) bool {
	if sidecar == nil {
		return true
	}
	_, ok := sidecar.(rds.DockerSidecar)
	return ok
}

func isDockerContainerNameConflict(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "already in use") ||
		strings.Contains(msg, "conflict") && strings.Contains(msg, "container name")
}

func startRDSSidecar(ctx context.Context, sidecar rds.Sidecar, id string, opts rds.StartOptions) (int, string, error) {
	hostPort, containerName, err := sidecar.Start(ctx, opts)
	if err == nil || !usesDockerSidecar(sidecar) || !isDockerContainerNameConflict(err) {
		return hostPort, containerName, err
	}
	_ = sidecar.Stop(ctx, rds.DockerContainerName(id))
	return sidecar.Start(ctx, opts)
}

func isDockerSidecarStartError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "executable file not found") ||
		strings.Contains(msg, "not found in $path") ||
		strings.Contains(msg, "cannot connect to the docker daemon") {
		return true
	}
	if !strings.Contains(msg, "docker") {
		return false
	}
	return strings.Contains(msg, "docker run:") ||
		strings.Contains(msg, "exit status 125") ||
		strings.Contains(msg, "too many requests") ||
		strings.Contains(msg, "failed to resolve reference") ||
		strings.Contains(msg, "unable to find image")
}

func applyRDS(ctx context.Context, store *state.SQLiteStore, fixture RDSFixture, opts ApplyOptions) error {
	if len(fixture.SubnetGroups) == 0 && len(fixture.ParameterGroups) == 0 && len(fixture.Instances) == 0 {
		return nil
	}

	region := opts.Region
	if region == "" {
		region = "us-east-1"
	}
	accountID := opts.AccountID
	if accountID == "" {
		accountID = defaultAccountID
	}

	sidecar := opts.RDSSidecar
	if sidecar == nil {
		sidecar = rds.DockerSidecar{}
	}

	for i, g := range fixture.SubnetGroups {
		if g.Name == "" {
			return fmt.Errorf("rds.subnetGroups[%d].name is required", i)
		}
		if len(g.SubnetIDs) == 0 {
			return fmt.Errorf("rds.subnetGroups[%d].subnetIds is required", i)
		}
		if _, err := store.GetSubnetGroup(ctx, g.Name); err == nil {
			return fmt.Errorf("rds.subnetGroups[%d] %q already exists", i, g.Name)
		} else if !errors.Is(err, state.ErrRDSSubnetGroupNotFound) {
			return fmt.Errorf("rds.subnetGroups[%d] %q: %w", i, g.Name, err)
		}
		now := time.Now().UTC().Format(time.RFC3339)
		if err := store.CreateSubnetGroup(ctx, state.StoredRDSSubnetGroup{
			Name:        g.Name,
			Description: g.Description,
			SubnetIDs:   g.SubnetIDs,
			ARN:         rdsSubnetGroupARN(region, accountID, g.Name),
			CreatedAt:   now,
		}); err != nil {
			return fmt.Errorf("rds.subnetGroups[%d] %q: %w", i, g.Name, err)
		}
	}

	for i, g := range fixture.ParameterGroups {
		if g.Name == "" {
			return fmt.Errorf("rds.parameterGroups[%d].name is required", i)
		}
		if g.Family == "" {
			return fmt.Errorf("rds.parameterGroups[%d].family is required", i)
		}
		if _, err := store.GetParameterGroup(ctx, g.Name); err == nil {
			return fmt.Errorf("rds.parameterGroups[%d] %q already exists", i, g.Name)
		} else if !errors.Is(err, state.ErrRDSParameterGroupNotFound) {
			return fmt.Errorf("rds.parameterGroups[%d] %q: %w", i, g.Name, err)
		}
		now := time.Now().UTC().Format(time.RFC3339)
		if err := store.CreateParameterGroup(ctx, state.StoredRDSParameterGroup{
			Name:        g.Name,
			Family:      g.Family,
			Description: g.Description,
			ARN:         rdsParameterGroupARN(region, accountID, g.Name),
			CreatedAt:   now,
		}); err != nil {
			return fmt.Errorf("rds.parameterGroups[%d] %q: %w", i, g.Name, err)
		}
	}

	for i, inst := range fixture.Instances {
		id := strings.TrimSpace(inst.Identifier)
		if id == "" {
			return fmt.Errorf("rds.instances[%d].identifier is required", i)
		}
		if usesDockerSidecar(sidecar) && !dockerAvailable() {
			fmt.Fprintf(os.Stderr,
				"warn: skipping RDS seed instance %q (docker not available on PATH — required for Postgres sidecar on Simulith runtime host)\n",
				id)
			continue
		}
		engine := strings.ToLower(strings.TrimSpace(inst.Engine))
		if engine == "" {
			engine = "postgres"
		}
		if engine != "postgres" {
			return fmt.Errorf("rds.instances[%d] %q: only postgres engine is supported", i, id)
		}
		if _, err := store.GetInstance(ctx, id); err == nil {
			return fmt.Errorf("rds.instances[%d] %q already exists", i, id)
		} else if !errors.Is(err, state.ErrRDSInstanceNotFound) {
			return fmt.Errorf("rds.instances[%d] %q: %w", i, id, err)
		}

		subnetGroup := strings.TrimSpace(inst.DBSubnetGroupName)
		if subnetGroup != "" {
			if _, err := store.GetSubnetGroup(ctx, subnetGroup); err != nil {
				return fmt.Errorf("rds.instances[%d] %q subnet group %q: %w", i, id, subnetGroup, err)
			}
		}
		paramGroup := strings.TrimSpace(inst.DBParameterGroupName)
		if paramGroup != "" {
			if _, err := store.GetParameterGroup(ctx, paramGroup); err != nil {
				return fmt.Errorf("rds.instances[%d] %q parameter group %q: %w", i, id, paramGroup, err)
			}
		}

		resourceID, err := rdsDBIResourceID()
		if err != nil {
			return fmt.Errorf("rds.instances[%d] %q: generate resource id: %w", i, id, err)
		}

		port := inst.Port
		if port <= 0 {
			port = 5432
		}
		class := strings.TrimSpace(inst.DBInstanceClass)
		if class == "" {
			class = "db.t3.micro"
		}
		engineVersion := strings.TrimSpace(inst.EngineVersion)
		if engineVersion == "" {
			engineVersion = "15.13"
		}

		hostPort, containerName, err := startRDSSidecar(ctx, sidecar, id, rds.StartOptions{
			Identifier: id,
			DBName:     strings.TrimSpace(inst.DBName),
			Username:   strings.TrimSpace(inst.MasterUsername),
			Password:   inst.MasterUserPassword,
			Port:       port,
		})
		if err != nil {
			if usesDockerSidecar(sidecar) && isDockerSidecarStartError(err) {
				fmt.Fprintf(os.Stderr,
					"warn: skipping RDS seed instance %q (Postgres sidecar needs docker on Simulith runtime host, not only on verify client)\n",
					id)
				continue
			}
			return fmt.Errorf("rds.instances[%d] %q sidecar: %w", i, id, err)
		}

		now := time.Now().UTC().Format(time.RFC3339)
		stored := state.StoredRDSInstance{
			Identifier:         id,
			ResourceID:         resourceID,
			ARN:                rdsInstanceARN(region, accountID, id),
			Engine:             engine,
			EngineVersion:      engineVersion,
			InstanceClass:      class,
			AllocatedStorage:   20,
			StorageType:        "gp3",
			DBName:             strings.TrimSpace(inst.DBName),
			MasterUsername:     strings.TrimSpace(inst.MasterUsername),
			MasterPassword:     inst.MasterUserPassword,
			Port:               port,
			SubnetGroupName:    subnetGroup,
			ParameterGroupName: paramGroup,
			Status:             "available",
			EndpointAddress:    "127.0.0.1",
			EndpointPort:       hostPort,
			ContainerName:      containerName,
			HostPort:           hostPort,
			SkipFinalSnapshot:  true,
			CreatedAt:          now,
		}
		if err := store.CreateInstance(ctx, stored); err != nil {
			_ = sidecar.Stop(ctx, containerName)
			return fmt.Errorf("rds.instances[%d] %q: %w", i, id, err)
		}
	}

	return nil
}

func stopRDSSidecars(ctx context.Context, store *state.SQLiteStore, sidecar rds.Sidecar) error {
	instances, err := store.ListInstances(ctx, nil)
	if err != nil {
		return fmt.Errorf("list rds instances: %w", err)
	}
	if sidecar == nil {
		sidecar = rds.DockerSidecar{}
	}
	if usesDockerSidecar(sidecar) && !dockerAvailable() {
		return nil
	}
	for _, inst := range instances {
		if inst.ContainerName == "" {
			continue
		}
		if err := sidecar.Stop(ctx, inst.ContainerName); err != nil {
			return fmt.Errorf("stop rds sidecar %q: %w", inst.ContainerName, err)
		}
	}
	return nil
}

func rdsSubnetGroupARN(region, accountID, name string) string {
	return fmt.Sprintf("arn:aws:rds:%s:%s:subgrp:%s", region, accountID, name)
}

func rdsParameterGroupARN(region, accountID, name string) string {
	return fmt.Sprintf("arn:aws:rds:%s:%s:pg:%s", region, accountID, name)
}

func rdsInstanceARN(region, accountID, identifier string) string {
	return fmt.Sprintf("arn:aws:rds:%s:%s:db:%s", region, accountID, identifier)
}

func rdsDBIResourceID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "db-" + strings.ToUpper(hex.EncodeToString(b)), nil
}
