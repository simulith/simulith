package queryresp

import (
	"fmt"
	"net/http"
)

const (
	stsXMLNS        = "https://sts.amazonaws.com/doc/2011-06-15/"
	stsAccountID    = "000000000000"
	stsCallerARN    = "arn:aws:iam::000000000000:user/simulith"
	stsCallerUserID = "AIDASIMULITHLOCAL00"
)

// WriteSTSGetCallerIdentity writes the AWS Query GetCallerIdentity result.
func WriteSTSGetCallerIdentity(w http.ResponseWriter) {
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<GetCallerIdentityResponse xmlns="%s">`+"\n"+
		`  <GetCallerIdentityResult>`+"\n"+
		`    <Arn>%s</Arn>`+"\n"+
		`    <UserId>%s</UserId>`+"\n"+
		`    <Account>%s</Account>`+"\n"+
		`  </GetCallerIdentityResult>`+"\n"+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</GetCallerIdentityResponse>`+"\n",
		stsXMLNS, escapeXML(stsCallerARN), escapeXML(stsCallerUserID), escapeXML(stsAccountID), newRequestID())

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}
