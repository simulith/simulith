package lambda

import "os/exec"

// InvokeRuntimesOnPATH reports subprocess runtimes available for Lambda invoke on this host.
func InvokeRuntimesOnPATH() map[string]bool {
	nodeOK := false
	if p, err := exec.LookPath("node"); err == nil && p != "" {
		nodeOK = true
	}
	pythonOK := false
	if p, err := exec.LookPath("python3"); err == nil && p != "" {
		pythonOK = true
	}
	javaOK := false
	if p, err := exec.LookPath("java"); err == nil && p != "" {
		javaOK = true
	}
	return map[string]bool{
		"node":     nodeOK,
		"python3":  pythonOK,
		"java":     javaOK,
		"provided": true, // bootstrap binary from deployment package; no host runtime required
	}
}
