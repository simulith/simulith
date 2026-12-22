package cognito

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/simulith/simulith/runtime/internal/state"
)

const defaultVerificationEmailSource = "noreply@simulith.local"

type outboxWriter interface {
	PutOutboxMessage(ctx context.Context, msg state.StoredSESOutboxMessage) error
}

func outboxFromStore(store state.CognitoStore) outboxWriter {
	w, _ := store.(outboxWriter)
	return w
}

func resolveVerificationDestination(username string, attrs []map[string]string) string {
	email := strings.TrimSpace(attrValue(attrs, "email"))
	if email != "" {
		return email
	}
	u := strings.TrimSpace(username)
	if strings.Contains(u, "@") {
		return u
	}
	return ""
}

func (h *Handler) deliverVerificationCode(ctx context.Context, purpose, poolID, username string, attrs []map[string]string, code string) {
	if h.outbox == nil {
		h.outbox = outboxFromStore(h.Store)
	}
	if h.outbox == nil {
		return
	}
	dest := resolveVerificationDestination(username, attrs)
	if dest == "" {
		return
	}

	var subject, text, html string
	switch purpose {
	case codePurposeSignUp:
		subject = "Your Simulith Cognito verification code"
		text = fmt.Sprintf("Your confirmation code is %s.\n\nUser pool: %s\nUsername: %s", code, poolID, username)
		html = fmt.Sprintf("<p>Your confirmation code is <strong>%s</strong>.</p><p>User pool: %s<br>Username: %s</p>", code, poolID, username)
	case codePurposeReset:
		subject = "Your Simulith Cognito password reset code"
		text = fmt.Sprintf("Your password reset code is %s.\n\nUser pool: %s\nUsername: %s", code, poolID, username)
		html = fmt.Sprintf("<p>Your password reset code is <strong>%s</strong>.</p><p>User pool: %s<br>Username: %s</p>", code, poolID, username)
	default:
		return
	}

	destJSON, _ := json.Marshal([]string{dest})
	now := time.Now().UTC().Format(time.RFC3339)
	msg := state.StoredSESOutboxMessage{
		MessageID:    uuid.NewString(),
		Source:       defaultVerificationEmailSource,
		Destinations: string(destJSON),
		Subject:      subject,
		HTMLBody:     html,
		TextBody:     text,
		CreatedAt:    now,
	}
	_ = h.outbox.PutOutboxMessage(ctx, msg)
}
