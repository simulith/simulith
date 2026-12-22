package protocol

import (
	"net/http"

	"github.com/simulith/simulith/runtime/internal/protocol/queryresp"
)

// QueryFault aliases queryresp.Fault for protocol handlers.
type QueryFault = queryresp.Fault

// SenderFault builds a Sender-type query fault.
func SenderFault(code, message string) QueryFault {
	return queryresp.SenderFault(code, message)
}

// WriteQueryError serializes fault as an AWS Query XML error response.
func WriteQueryError(w http.ResponseWriter, apiVersion string, fault QueryFault) {
	queryresp.WriteError(w, apiVersion, fault)
}

// WriteCreateQueueResponse writes a CreateQueue XML success response.
func WriteCreateQueueResponse(w http.ResponseWriter, queueURL string) {
	queryresp.WriteCreateQueue(w, queueURL)
}
