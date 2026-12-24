package cli_test

import (
	"testing"
	"time"

	"github.com/simulith/simulith/runtime/cli"
	verifycost "github.com/simulith/simulith/runtime/internal/verify/cost"
)

func TestVerifyDefaultTimeouts(t *testing.T) {
	cli.ResetVerifyFlags()

	root := cli.RootCommand()
	verifyCmd, _, err := root.Find([]string{"verify"})
	if err != nil {
		t.Fatalf("find verify: %v", err)
	}

	const defaultService = 20 * time.Minute
	want := map[string]time.Duration{
		"cost": verifycost.DefaultTimeout,
	}

	for _, sub := range verifyCmd.Commands() {
		if sub.Hidden {
			continue
		}
		f := sub.Flags().Lookup("timeout")
		if f == nil {
			continue
		}
		expected := defaultService
		if override, ok := want[sub.Name()]; ok {
			expected = override
		}
		got, err := time.ParseDuration(f.DefValue)
		if err != nil {
			t.Fatalf("parse default for verify %s: %v", sub.Name(), err)
		}
		if got != expected {
			t.Errorf("verify %s --timeout default: got %v want %v", sub.Name(), got, expected)
		}
	}
}

func TestVerifyCostTimeoutDoesNotOverwriteServiceTimeout(t *testing.T) {
	cli.ResetVerifyFlags()
	if err := cli.ParseVerifySubcommandFlags("cost", []string{"--timeout", "1s"}); err != nil {
		t.Fatalf("parse cost flags: %v", err)
	}
	if err := cli.ParseVerifySubcommandFlags("dynamodb", []string{}); err != nil {
		t.Fatalf("parse dynamodb flags: %v", err)
	}
	if got := cli.VerifyBoundTimeout("cost"); got != time.Second {
		t.Fatalf("cost timeout: got %v want 1s", got)
	}
	if got := cli.VerifyBoundTimeout("dynamodb"); got != 20*time.Minute {
		t.Fatalf("dynamodb timeout after cost parse: got %v want 20m", got)
	}
}