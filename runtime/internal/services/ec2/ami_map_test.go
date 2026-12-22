package ec2

import "testing"

func TestResolveAMISidecar_default(t *testing.T) {
	t.Parallel()
	spec := ResolveAMISidecar("ami-0123456789abcdef0")
	if spec.DockerImage == "" || spec.ContainerSSHPort <= 0 {
		t.Fatalf("spec %+v", spec)
	}
}