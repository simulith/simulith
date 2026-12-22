package seed

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

func eventBridgeRuleARN(region, accountID, name string) string {
	return fmt.Sprintf("arn:aws:events:%s:%s:rule/%s", region, accountID, name)
}

func applyEventBridge(ctx context.Context, store *state.SQLiteStore, fixture EventBridgeFixture, opts ApplyOptions) error {
	if len(fixture.Rules) == 0 {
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

	for i, rule := range fixture.Rules {
		if rule.Name == "" {
			return fmt.Errorf("eventbridge.rules[%d].name is required", i)
		}
		bus := rule.EventBusName
		if bus == "" {
			bus = "default"
		}
		if _, err := store.GetRule(ctx, bus, rule.Name); err == nil {
			return fmt.Errorf("eventbridge.rules[%d] %q already exists", i, rule.Name)
		} else if err != state.ErrEventBridgeRuleNotFound {
			return fmt.Errorf("eventbridge.rules[%d] %q: %w", i, rule.Name, err)
		}

		stateVal := strings.ToUpper(strings.TrimSpace(rule.State))
		if stateVal == "" {
			stateVal = "ENABLED"
		}
		if stateVal != "ENABLED" && stateVal != "DISABLED" {
			return fmt.Errorf("eventbridge.rules[%d].state must be ENABLED or DISABLED", i)
		}
		createdAt := rule.CreatedAt
		if createdAt == "" {
			createdAt = time.Now().UTC().Format(time.RFC3339)
		}

		if err := store.PutRule(ctx, state.StoredEventBridgeRule{
			Name:               rule.Name,
			ARN:                eventBridgeRuleARN(region, accountID, rule.Name),
			ScheduleExpression: rule.ScheduleExpression,
			State:              stateVal,
			Description:        rule.Description,
			EventBusName:       bus,
			CreatedAt:          createdAt,
		}); err != nil {
			return fmt.Errorf("eventbridge.rules[%d] %q: %w", i, rule.Name, err)
		}

		if len(rule.Targets) == 0 {
			continue
		}
		targets := make([]state.StoredEventBridgeTarget, 0, len(rule.Targets))
		for j, t := range rule.Targets {
			arn := t.ARN
			if arn == "" {
				fnName := t.FunctionName
				if fnName == "" {
					return fmt.Errorf("eventbridge.rules[%d].targets[%d]: arn or functionName required", i, j)
				}
				if _, err := store.GetFunction(ctx, fnName); err != nil {
					return fmt.Errorf("eventbridge.rules[%d].targets[%d] function %q: %w", i, j, fnName, err)
				}
				arn = lambdaFunctionArn(region, accountID, fnName)
			}
			targets = append(targets, state.StoredEventBridgeTarget{
				EventBusName: bus,
				RuleName:     rule.Name,
				TargetID:     t.ID,
				ARN:          arn,
				InputJSON:    t.InputJSON,
			})
		}
		if err := store.PutTargets(ctx, bus, rule.Name, targets); err != nil {
			return fmt.Errorf("eventbridge.rules[%d] %q targets: %w", i, rule.Name, err)
		}
	}

	return nil
}
