package protocol

import (
	"net/http"
	"strings"
)

// AWSMultiplexHandler routes POST / to AWS JSON or AWS Query handlers.
type AWSMultiplexHandler struct {
	JSON  *AWSJSONHandler
	Query *AWSQueryHandler
}

// NewAWSMultiplexHandler builds a multiplexed AWS protocol entrypoint.
func NewAWSMultiplexHandler(jsonHandler *AWSJSONHandler, queryHandler *AWSQueryHandler) *AWSMultiplexHandler {
	return &AWSMultiplexHandler{JSON: jsonHandler, Query: queryHandler}
}

// ServeHTTP implements http.Handler.
func (h *AWSMultiplexHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}

	body, err := ReadRequestBody(r)
	if err != nil {
		if isFormContentType(r) {
			WriteQueryError(w, "", SenderFault("InvalidParameterValue", err.Error()))
			return
		}
		h.JSON.ServeHTTP(w, CloneRequestWithBody(r, []byte{}))
		return
	}

	r2 := CloneRequestWithBody(r, body)
	if IsAWSQueryRequest(r, body) {
		h.Query.serveWithBody(w, r2, body)
		return
	}
	h.JSON.ServeHTTP(w, r2)
}

func isFormContentType(r *http.Request) bool {
	return strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "application/x-www-form-urlencoded")
}
