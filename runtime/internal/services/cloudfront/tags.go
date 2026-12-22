package cloudfront

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"strings"
)

type cloudFrontTag struct {
	Key   string `xml:"Key" json:"Key"`
	Value string `xml:"Value" json:"Value"`
}

func parseTagsFromBody(body []byte) []cloudFrontTag {
	var wrapped struct {
		Tags struct {
			Items []cloudFrontTag `xml:"Items>Tag"`
		} `xml:"Tags"`
	}
	if err := xml.Unmarshal(body, &wrapped); err == nil && len(wrapped.Tags.Items) > 0 {
		return wrapped.Tags.Items
	}
	var direct struct {
		Items []cloudFrontTag `xml:"Items>Tag"`
	}
	if err := xml.Unmarshal(body, &direct); err == nil {
		return direct.Items
	}
	return nil
}

func tagsJSON(tags []cloudFrontTag) string {
	if len(tags) == 0 {
		return "[]"
	}
	b, err := json.Marshal(tags)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func parseStoredTags(raw string) []cloudFrontTag {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" {
		return nil
	}
	var tags []cloudFrontTag
	if err := json.Unmarshal([]byte(raw), &tags); err != nil {
		return nil
	}
	return tags
}

func mergeTags(existing, incoming []cloudFrontTag) []cloudFrontTag {
	byKey := make(map[string]string, len(existing)+len(incoming))
	order := make([]string, 0, len(existing)+len(incoming))
	for _, tag := range existing {
		if tag.Key == "" {
			continue
		}
		if _, ok := byKey[tag.Key]; !ok {
			order = append(order, tag.Key)
		}
		byKey[tag.Key] = tag.Value
	}
	for _, tag := range incoming {
		if tag.Key == "" {
			continue
		}
		if _, ok := byKey[tag.Key]; !ok {
			order = append(order, tag.Key)
		}
		byKey[tag.Key] = tag.Value
	}
	out := make([]cloudFrontTag, 0, len(order))
	for _, key := range order {
		out = append(out, cloudFrontTag{Key: key, Value: byKey[key]})
	}
	return out
}

func buildTagsResponse(raw string) []byte {
	tags := parseStoredTags(raw)
	var b strings.Builder
	b.WriteString(`<Tags xmlns="`)
	b.WriteString(cfXMLNS)
	b.WriteString(`"><Items>`)
	for _, tag := range tags {
		b.WriteString(`<Tag>`)
		writeElem(&b, "Key", tag.Key)
		writeElem(&b, "Value", tag.Value)
		b.WriteString(`</Tag>`)
	}
	b.WriteString(`</Items></Tags>`)
	return []byte(b.String())
}

func (h *Handler) serveTagResource(w http.ResponseWriter, r *http.Request) {
	id, ok := distributionIDFromARN(r.URL.Query().Get("Resource"))
	if !ok {
		writeRESTError(w, http.StatusBadRequest, "InvalidArgument", "Resource is required")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeRESTError(w, http.StatusBadRequest, "InvalidArgument", "Unable to read request body")
		return
	}
	incoming := parseTagsFromBody(body)
	if len(incoming) == 0 {
		writeRESTError(w, http.StatusBadRequest, "InvalidArgument", "Tags are required")
		return
	}
	dist, err := h.getDistribution(r.Context(), id)
	if err != nil {
		writeRESTErrorFromErr(w, err)
		return
	}
	merged := mergeTags(parseStoredTags(dist.TagsJSON), incoming)
	dist.TagsJSON = tagsJSON(merged)
	if err := h.Store.UpdateDistribution(r.Context(), *dist); err != nil {
		writeRESTErrorFromErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
