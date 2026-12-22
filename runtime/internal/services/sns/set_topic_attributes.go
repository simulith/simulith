package sns

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
	"github.com/simulith/simulith/runtime/internal/state"
)

// setTopicAttributes accepts Terraform/provider topic tuning attributes (no-op persistence).
func (h *Handler) setTopicAttributes(ctx context.Context, w http.ResponseWriter, values url.Values) {
	arn := strings.TrimSpace(values.Get("TopicArn"))
	if arn == "" {
		writeSNSFault(w, "InvalidParameter", "Invalid parameter: TopicArn")
		return
	}
	name := strings.TrimSpace(values.Get("AttributeName"))
	if name == "" {
		writeSNSFault(w, "InvalidParameter", "Invalid parameter: AttributeName")
		return
	}
	topic, err := h.Store.GetTopicByARN(ctx, arn)
	if err != nil {
		if errors.Is(err, state.ErrSNSTopicNotFound) {
			writeSNSFault(w, "NotFound", "Topic does not exist")
			return
		}
		writeSNSFault(w, "InternalError", "failed to set topic attributes")
		return
	}
	value := values.Get("AttributeValue")
	switch name {
	case "FifoTopic":
		want := strings.EqualFold(strings.TrimSpace(value), "true")
		if want != topic.Fifo {
			writeSNSFault(w, "InvalidParameter", "Cannot change FIFO setting on an existing topic")
			return
		}
	case "DisplayName":
		if err := h.Store.UpdateTopicDisplayName(ctx, arn, value); err != nil {
			if errors.Is(err, state.ErrSNSTopicNotFound) {
				writeSNSFault(w, "NotFound", "Topic does not exist")
				return
			}
			writeSNSFault(w, "InternalError", "failed to set topic attributes")
			return
		}
	case "ContentBasedDeduplication":
		if !topic.Fifo {
			writeSNSFault(w, "InvalidParameter", "ContentBasedDeduplication is only valid for FIFO topics")
			return
		}
		enabled := strings.EqualFold(strings.TrimSpace(value), "true")
		if strings.TrimSpace(value) != "" && !enabled && !strings.EqualFold(value, "false") {
			writeSNSFault(w, "InvalidParameter", "Invalid parameter: ContentBasedDeduplication")
			return
		}
		if err := h.Store.UpdateTopicFIFO(ctx, arn, true, enabled); err != nil {
			writeSNSFault(w, "InternalError", "failed to set topic attributes")
			return
		}
	}
	queryresp.WriteSNSEmpty(w, "SetTopicAttributes")
}
