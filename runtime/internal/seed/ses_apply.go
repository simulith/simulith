package seed

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/simulith/simulith/runtime/internal/state"
)

const sesVerificationSuccess = "Success"

func applySES(ctx context.Context, store *state.SQLiteStore, fixture SESFixture) error {
	if len(fixture.Identities) == 0 && len(fixture.Templates) == 0 && len(fixture.OutboxMessages) == 0 {
		return nil
	}

	for i, id := range fixture.Identities {
		if id.Email == "" {
			return fmt.Errorf("ses.identities[%d].email is required", i)
		}
		if _, err := store.GetIdentity(ctx, id.Email); err == nil {
			return fmt.Errorf("ses.identities[%d] %q already exists", i, id.Email)
		} else if err != state.ErrSESIdentityNotFound {
			return fmt.Errorf("ses.identities[%d] %q: %w", i, id.Email, err)
		}
		createdAt := id.CreatedAt
		if createdAt == "" {
			createdAt = time.Now().UTC().Format(time.RFC3339)
		}
		if err := store.PutIdentity(ctx, state.StoredSESIdentity{
			Identity:           id.Email,
			VerificationStatus: sesVerificationSuccess,
			CreatedAt:          createdAt,
		}); err != nil {
			return fmt.Errorf("ses.identities[%d] %q: %w", i, id.Email, err)
		}
	}

	for i, tmpl := range fixture.Templates {
		if tmpl.Name == "" {
			return fmt.Errorf("ses.templates[%d].name is required", i)
		}
		if _, err := store.GetTemplate(ctx, tmpl.Name); err == nil {
			return fmt.Errorf("ses.templates[%d] %q already exists", i, tmpl.Name)
		} else if err != state.ErrSESTemplateNotFound {
			return fmt.Errorf("ses.templates[%d] %q: %w", i, tmpl.Name, err)
		}
		createdAt := tmpl.CreatedAt
		if createdAt == "" {
			createdAt = time.Now().UTC().Format(time.RFC3339)
		}
		updatedAt := tmpl.UpdatedAt
		if updatedAt == "" {
			updatedAt = createdAt
		}
		if err := store.CreateTemplate(ctx, state.StoredSESTemplate{
			Name:      tmpl.Name,
			Subject:   tmpl.Subject,
			HTML:      tmpl.HTMLPart,
			Text:      tmpl.TextPart,
			CreatedAt: createdAt,
			UpdatedAt: updatedAt,
		}); err != nil {
			return fmt.Errorf("ses.templates[%d] %q: %w", i, tmpl.Name, err)
		}
	}

	for i, msg := range fixture.OutboxMessages {
		if msg.Source == "" {
			return fmt.Errorf("ses.outboxMessages[%d].source is required", i)
		}
		if len(msg.ToAddresses) == 0 {
			return fmt.Errorf("ses.outboxMessages[%d].toAddresses is required", i)
		}
		if msg.TemplateName != "" {
			if _, err := store.GetTemplate(ctx, msg.TemplateName); err != nil {
				return fmt.Errorf("ses.outboxMessages[%d] template %q: %w", i, msg.TemplateName, err)
			}
		}
		destJSON, err := json.Marshal(msg.ToAddresses)
		if err != nil {
			return fmt.Errorf("ses.outboxMessages[%d]: marshal toAddresses: %w", i, err)
		}
		createdAt := msg.CreatedAt
		if createdAt == "" {
			createdAt = time.Now().UTC().Format(time.RFC3339)
		}
		messageID := msg.MessageID
		if messageID == "" {
			messageID = uuid.NewString()
		}
		if err := store.PutOutboxMessage(ctx, state.StoredSESOutboxMessage{
			MessageID:    messageID,
			Source:       msg.Source,
			Destinations: string(destJSON),
			Subject:      msg.Subject,
			HTMLBody:     msg.HTMLBody,
			TextBody:     msg.TextBody,
			RawData:      msg.RawData,
			TemplateName: msg.TemplateName,
			TemplateData: msg.TemplateData,
			CreatedAt:    createdAt,
		}); err != nil {
			return fmt.Errorf("ses.outboxMessages[%d]: %w", i, err)
		}
	}

	return nil
}
