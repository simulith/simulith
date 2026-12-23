package lambda

import "testing"

func TestPythonOnPATH_matchesLookPythonExecutable(t *testing.T) {
	got := pythonOnPATH()
	_, err := lookPythonExecutable(OSExecutor{})
	if got != (err == nil) {
		t.Fatalf("pythonOnPATH=%v lookPythonExecutable err=%v", got, err)
	}
}