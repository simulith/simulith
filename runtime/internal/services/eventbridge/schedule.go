package eventbridge

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/simulith/simulith/runtime/internal/state"
)

const defaultSchedulePollInterval = time.Second

var rateExprRE = regexp.MustCompile(`(?i)^rate\(\s*(\d+)\s+(minute|minutes|hour|hours|day|days)\s*\)$`)

// StartSchedulePoller runs background schedule→Lambda firing until cancel is called.
func (h *Handler) StartSchedulePoller(parent context.Context, logger *slog.Logger) context.CancelFunc {
	ctx, cancel := context.WithCancel(parent)
	if logger == nil {
		logger = h.Logger
	}
	if logger == nil {
		logger = slog.Default()
	}
	go h.runSchedulePoller(ctx, logger, defaultSchedulePollInterval)
	return cancel
}

func (h *Handler) runSchedulePoller(ctx context.Context, logger *slog.Logger, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := h.FireDueRules(ctx, time.Now().UTC()); err != nil && logger != nil {
				logger.Error("eventbridge schedule poll", "error", err)
			}
		}
	}
}

// FireDueRules invokes Lambda targets for enabled rules that are due.
func (h *Handler) FireDueRules(ctx context.Context, now time.Time) error {
	if h.Store == nil || h.Lambda == nil {
		return nil
	}
	rules, err := h.Store.ListRules(ctx, "")
	if err != nil {
		return err
	}
	for i := range rules {
		rule := &rules[i]
		if !strings.EqualFold(rule.State, "ENABLED") {
			continue
		}
		due, err := ruleIsDue(rule, now)
		if err != nil || !due {
			continue
		}
		if err := h.fireRule(ctx, rule, now); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handler) fireRule(ctx context.Context, rule *state.StoredEventBridgeRule, now time.Time) error {
	eventPayload, err := scheduledEventJSON(rule, now, h.Region, h.AccountID)
	if err != nil {
		return err
	}
	if err := h.invokeRuleTargets(ctx, rule, eventPayload); err != nil {
		return err
	}
	return h.Store.TouchRuleInvoked(ctx, rule.EventBusName, rule.Name, now.Format(time.RFC3339))
}

func ruleIsDue(rule *state.StoredEventBridgeRule, now time.Time) (bool, error) {
	if strings.TrimSpace(rule.ScheduleExpression) == "" {
		return false, nil
	}
	interval, err := parseScheduleInterval(rule.ScheduleExpression)
	if err != nil {
		return false, err
	}
	if rule.LastInvokedAt == "" {
		return true, nil
	}
	last, err := time.Parse(time.RFC3339, rule.LastInvokedAt)
	if err != nil {
		return true, nil
	}
	return !now.Before(last.Add(interval)), nil
}

func parseScheduleInterval(expr string) (time.Duration, error) {
	expr = strings.TrimSpace(expr)
	if m := rateExprRE.FindStringSubmatch(expr); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil || n < 1 {
			return 0, fmt.Errorf("invalid rate value")
		}
		unit := strings.ToLower(m[2])
		switch unit {
		case "minute", "minutes":
			return time.Duration(n) * time.Minute, nil
		case "hour", "hours":
			return time.Duration(n) * time.Hour, nil
		case "day", "days":
			return time.Duration(n) * 24 * time.Hour, nil
		}
	}
	lower := strings.ToLower(expr)
	if strings.HasPrefix(lower, "cron(") {
		// Local approximation: fire about once per minute.
		return time.Minute, nil
	}
	return 0, fmt.Errorf("unsupported schedule expression %q", expr)
}

func functionNameFromARN(arn string) (string, bool) {
	arn = strings.TrimSpace(arn)
	if arn == "" {
		return "", false
	}
	if !strings.Contains(arn, ":") {
		return arn, true // bare function name
	}
	// arn:aws:lambda:region:account:function:name[:qualifier]
	parts := strings.Split(arn, ":")
	if len(parts) < 7 || parts[2] != "lambda" || parts[5] != "function" {
		return "", false
	}
	return parts[6], true
}

func scheduledEventJSON(rule *state.StoredEventBridgeRule, now time.Time, region, accountID string) ([]byte, error) {
	id, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{
		"version":     "0",
		"id":          id,
		"detail-type": "Scheduled Event",
		"source":      "aws.events",
		"account":     accountID,
		"time":        now.Format(time.RFC3339),
		"region":      region,
		"resources":   []string{rule.ARN},
		"detail":      map[string]any{},
	}
	return json.Marshal(payload)
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
