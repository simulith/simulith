package ec2

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"
)

// SidecarImageSpec is the Docker image and SSH port mapping for an EC2 AMI.
type SidecarImageSpec struct {
	DockerImage      string
	ContainerSSHPort int
}

var (
	amiMapOnce sync.Once
	amiMap     map[string]SidecarImageSpec
)

func defaultSidecarImageSpec() SidecarImageSpec {
	port := 2222
	if raw := strings.TrimSpace(os.Getenv("SIMULITH_EC2_CONTAINER_SSH_PORT")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			port = n
		}
	}
	return SidecarImageSpec{
		DockerImage:      sshImage(),
		ContainerSSHPort: port,
	}
}

// ResolveAMISidecar maps an EC2 ImageId to a local Docker image for the SSH sidecar.
func ResolveAMISidecar(imageID string) SidecarImageSpec {
	imageID = strings.TrimSpace(imageID)
	spec := defaultSidecarImageSpec()
	amiMapOnce.Do(loadAMIMapFromEnv)
	if entry, ok := amiMap[imageID]; ok {
		if entry.DockerImage != "" {
			spec.DockerImage = entry.DockerImage
		}
		if entry.ContainerSSHPort > 0 {
			spec.ContainerSSHPort = entry.ContainerSSHPort
		}
	}
	return spec
}

func loadAMIMapFromEnv() {
	amiMap = map[string]SidecarImageSpec{}
	raw := strings.TrimSpace(os.Getenv("SIMULITH_EC2_AMI_MAP"))
	if raw == "" {
		return
	}
	var simple map[string]string
	if err := json.Unmarshal([]byte(raw), &simple); err == nil {
		for ami, img := range simple {
			amiMap[strings.TrimSpace(ami)] = SidecarImageSpec{
				DockerImage:      strings.TrimSpace(img),
				ContainerSSHPort: defaultSidecarImageSpec().ContainerSSHPort,
			}
		}
		return
	}
	var rich map[string]SidecarImageSpec
	if err := json.Unmarshal([]byte(raw), &rich); err == nil {
		for ami, spec := range rich {
			amiMap[strings.TrimSpace(ami)] = spec
		}
	}
}