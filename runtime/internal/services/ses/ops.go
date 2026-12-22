package ses

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

var placeholderRe = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_]+)\s*\}\}`)

func (h *Handler) verifyEmailIdentity(w http.ResponseWriter, values url.Values) {
	email := strings.TrimSpace(values.Get("EmailAddress"))
	if email == "" {
		writeSESFault(w, "InvalidParameterValue", "EmailAddress is required")
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if err := h.Store.PutIdentity(context.Background(), state.StoredSESIdentity{
		Identity:           email,
		VerificationStatus: "Success",
		CreatedAt:          now,
	}); err != nil {
		writeSESFault(w, "InternalFailure", "failed to store identity")
		return
	}
	queryresp.WriteSESEmpty(w, "VerifyEmailIdentity")
}

func (h *Handler) deleteIdentity(w http.ResponseWriter, values url.Values) {
	id := strings.TrimSpace(values.Get("Identity"))
	if id == "" {
		writeSESFault(w, "InvalidParameterValue", "Identity is required")
		return
	}
	if _, err := h.Store.DeleteIdentity(context.Background(), id); err != nil {
		writeSESFault(w, "InternalFailure", "failed to delete identity")
		return
	}
	queryresp.WriteSESEmpty(w, "DeleteIdentity")
}

func (h *Handler) listIdentities(w http.ResponseWriter) {
	ids, err := h.Store.ListIdentities(context.Background())
	if err != nil {
		writeSESFault(w, "InternalFailure", "failed to list identities")
		return
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, id.Identity)
	}
	queryresp.WriteSESListIdentities(w, names)
}

func (h *Handler) getIdentityVerificationAttributes(w http.ResponseWriter, values url.Values) {
	idents := memberValues(values, "Identities")
	statuses := map[string]string{}
	for _, id := range idents {
		stored, err := h.Store.GetIdentity(context.Background(), id)
		if err != nil {
			if errors.Is(err, state.ErrSESIdentityNotFound) {
				continue
			}
			writeSESFault(w, "InternalFailure", "failed to load identity")
			return
		}
		statuses[id] = stored.VerificationStatus
	}
	queryresp.WriteSESGetIdentityVerificationAttributes(w, statuses)
}

func (h *Handler) createTemplate(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("Template.TemplateName"))
	if name == "" {
		writeSESFault(w, "InvalidParameterValue", "Template.TemplateName is required")
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	t := state.StoredSESTemplate{
		Name:      name,
		Subject:   values.Get("Template.SubjectPart"),
		HTML:      values.Get("Template.HtmlPart"),
		Text:      values.Get("Template.TextPart"),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := h.Store.CreateTemplate(context.Background(), t); err != nil {
		if errors.Is(err, state.ErrSESTemplateExists) {
			writeSESFault(w, "AlreadyExists", "Template already exists")
			return
		}
		writeSESFault(w, "InternalFailure", "failed to create template")
		return
	}
	queryresp.WriteSESEmpty(w, "CreateTemplate")
}

func (h *Handler) getTemplate(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("TemplateName"))
	if name == "" {
		writeSESFault(w, "InvalidParameterValue", "TemplateName is required")
		return
	}
	t, err := h.Store.GetTemplate(context.Background(), name)
	if err != nil {
		if errors.Is(err, state.ErrSESTemplateNotFound) {
			writeSESFault(w, "TemplateDoesNotExist", "Template does not exist")
			return
		}
		writeSESFault(w, "InternalFailure", "failed to load template")
		return
	}
	queryresp.WriteSESGetTemplate(w, t.Name, t.Subject, t.HTML, t.Text)
}

func (h *Handler) deleteTemplate(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("TemplateName"))
	if name == "" {
		writeSESFault(w, "InvalidParameterValue", "TemplateName is required")
		return
	}
	if _, err := h.Store.DeleteTemplate(context.Background(), name); err != nil {
		writeSESFault(w, "InternalFailure", "failed to delete template")
		return
	}
	queryresp.WriteSESEmpty(w, "DeleteTemplate")
}

func (h *Handler) updateTemplate(w http.ResponseWriter, values url.Values) {
	name := strings.TrimSpace(values.Get("Template.TemplateName"))
	if name == "" {
		writeSESFault(w, "InvalidParameterValue", "Template.TemplateName is required")
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	t := state.StoredSESTemplate{
		Name:      name,
		Subject:   values.Get("Template.SubjectPart"),
		HTML:      values.Get("Template.HtmlPart"),
		Text:      values.Get("Template.TextPart"),
		UpdatedAt: now,
	}
	if err := h.Store.UpdateTemplate(context.Background(), t); err != nil {
		if errors.Is(err, state.ErrSESTemplateNotFound) {
			writeSESFault(w, "TemplateDoesNotExist", "Template does not exist")
			return
		}
		writeSESFault(w, "InternalFailure", "failed to update template")
		return
	}
	queryresp.WriteSESEmpty(w, "UpdateTemplate")
}

func (h *Handler) listTemplates(w http.ResponseWriter) {
	templates, err := h.Store.ListTemplates(context.Background())
	if err != nil {
		writeSESFault(w, "InternalFailure", "failed to list templates")
		return
	}
	names := make([]string, 0, len(templates))
	for _, t := range templates {
		names = append(names, t.Name)
	}
	queryresp.WriteSESListTemplates(w, names)
}

func (h *Handler) sendEmail(w http.ResponseWriter, values url.Values) {
	source := strings.TrimSpace(values.Get("Source"))
	if source == "" {
		writeSESFault(w, "InvalidParameterValue", "Source is required")
		return
	}
	to := memberValues(values, "Destination.ToAddresses")
	cc := memberValues(values, "Destination.CcAddresses")
	bcc := memberValues(values, "Destination.BccAddresses")
	dest := append(append(append([]string{}, to...), cc...), bcc...)
	if len(dest) == 0 {
		writeSESFault(w, "InvalidParameterValue", "Destination requires at least one address")
		return
	}
	subject := values.Get("Message.Subject.Data")
	html := values.Get("Message.Body.Html.Data")
	text := values.Get("Message.Body.Text.Data")
	msgID, err := h.capture(source, dest, subject, html, text, "", "", "")
	if err != nil {
		writeSESFault(w, "InternalFailure", "failed to capture message")
		return
	}
	queryresp.WriteSESSend(w, "SendEmail", msgID)
}

func (h *Handler) sendTemplatedEmail(w http.ResponseWriter, values url.Values) {
	source := strings.TrimSpace(values.Get("Source"))
	templateName := strings.TrimSpace(values.Get("Template"))
	if source == "" || templateName == "" {
		writeSESFault(w, "InvalidParameterValue", "Source and Template are required")
		return
	}
	to := memberValues(values, "Destination.ToAddresses")
	cc := memberValues(values, "Destination.CcAddresses")
	bcc := memberValues(values, "Destination.BccAddresses")
	dest := append(append(append([]string{}, to...), cc...), bcc...)
	if len(dest) == 0 {
		writeSESFault(w, "InvalidParameterValue", "Destination requires at least one address")
		return
	}
	tmpl, err := h.Store.GetTemplate(context.Background(), templateName)
	if err != nil {
		if errors.Is(err, state.ErrSESTemplateNotFound) {
			writeSESFault(w, "TemplateDoesNotExist", "Template does not exist")
			return
		}
		writeSESFault(w, "InternalFailure", "failed to load template")
		return
	}
	dataRaw := values.Get("TemplateData")
	if dataRaw == "" {
		dataRaw = "{}"
	}
	vars := map[string]string{}
	var raw map[string]any
	if err := json.Unmarshal([]byte(dataRaw), &raw); err == nil {
		for k, v := range raw {
			vars[k] = stringify(v)
		}
	}
	subject := renderTemplate(tmpl.Subject, vars)
	html := renderTemplate(tmpl.HTML, vars)
	text := renderTemplate(tmpl.Text, vars)
	msgID, err := h.capture(source, dest, subject, html, text, "", templateName, dataRaw)
	if err != nil {
		writeSESFault(w, "InternalFailure", "failed to capture message")
		return
	}
	queryresp.WriteSESSend(w, "SendTemplatedEmail", msgID)
}

func (h *Handler) sendRawEmail(w http.ResponseWriter, values url.Values) {
	raw := values.Get("Data")
	if raw == "" {
		writeSESFault(w, "InvalidParameterValue", "Data is required")
		return
	}
	source := strings.TrimSpace(values.Get("Source"))
	dest := memberValues(values, "Destinations")
	msgID, err := h.capture(source, dest, "", "", "", raw, "", "")
	if err != nil {
		writeSESFault(w, "InternalFailure", "failed to capture message")
		return
	}
	queryresp.WriteSESSend(w, "SendRawEmail", msgID)
}

func (h *Handler) capture(source string, dest []string, subject, html, text, raw, templateName, templateData string) (string, error) {
	destJSON, _ := json.Marshal(dest)
	msgID := uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339)
	return msgID, h.Store.PutOutboxMessage(context.Background(), state.StoredSESOutboxMessage{
		MessageID:    msgID,
		Source:       source,
		Destinations: string(destJSON),
		Subject:      subject,
		HTMLBody:     html,
		TextBody:     text,
		RawData:      raw,
		TemplateName: templateName,
		TemplateData: templateData,
		CreatedAt:    now,
	})
}

func memberValues(values url.Values, prefix string) []string {
	var out []string
	key := prefix + ".member."
	for i := 1; i < 100; i++ {
		v := strings.TrimSpace(values.Get(key + strconv.Itoa(i)))
		if v == "" {
			break
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		if v := strings.TrimSpace(values.Get(prefix + ".member")); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func renderTemplate(s string, vars map[string]string) string {
	return placeholderRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := placeholderRe.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		if v, ok := vars[sub[1]]; ok {
			return v
		}
		return m
	})
}

func stringify(v any) string {
	switch t := v.(type) {
	case string:
		return t
	default:
		b, _ := json.Marshal(t)
		return string(b)
	}
}
