package costexplorer

import (
	"strings"
)

const (
	lambdaDefaultMemoryMB = 128
	lambdaUsageGBSecond   = "Lambda-GB-Second"
)

// LambdaInvokeFunctionName extracts the function name from a REST invoke path.
func LambdaInvokeFunctionName(path string) string {
	path = strings.Trim(path, "/")
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if p == "functions" && i+2 < len(parts) && parts[i+2] == "invocations" {
			return parts[i+1]
		}
	}
	return ""
}

// BillableGBSeconds converts Lambda memory and wall duration into billable GB-seconds (100ms minimum granularity).
func BillableGBSeconds(memoryMB int, durationMs int64) float64 {
	if memoryMB <= 0 {
		memoryMB = lambdaDefaultMemoryMB
	}
	if durationMs < 1 {
		durationMs = 1
	}
	billedMs := ((durationMs + 99) / 100) * 100
	return (float64(memoryMB) / 1024.0) * (float64(billedMs) / 1000.0)
}
