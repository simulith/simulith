package queryresp

import (
	"fmt"
	"net/http"
	"strings"
)

const sesXMLNS = "http://ses.amazonaws.com/doc/2010-12-01/"

// WriteSESEmpty writes an SES Query success with empty Result element.
func WriteSESEmpty(w http.ResponseWriter, action string) {
	writeSES(w, action, "  <"+action+"Result/>\n")
}

// WriteSESSend writes SendEmail / SendTemplatedEmail / SendRawEmail result.
func WriteSESSend(w http.ResponseWriter, action, messageID string) {
	inner := fmt.Sprintf("  <%sResult>\n    <MessageId>%s</MessageId>\n  </%sResult>\n",
		action, escapeXML(messageID), action)
	writeSES(w, action, inner)
}

// WriteSESListIdentities writes ListIdentities result.
func WriteSESListIdentities(w http.ResponseWriter, identities []string) {
	var b strings.Builder
	b.WriteString("  <ListIdentitiesResult>\n")
	b.WriteString("    <Identities>\n")
	for _, id := range identities {
		b.WriteString(fmt.Sprintf("      <member>%s</member>\n", escapeXML(id)))
	}
	b.WriteString("    </Identities>\n")
	b.WriteString("  </ListIdentitiesResult>\n")
	writeSES(w, "ListIdentities", b.String())
}

// WriteSESGetIdentityVerificationAttributes writes verification map.
func WriteSESGetIdentityVerificationAttributes(w http.ResponseWriter, statuses map[string]string) {
	var b strings.Builder
	b.WriteString("  <GetIdentityVerificationAttributesResult>\n")
	b.WriteString("    <VerificationAttributes>\n")
	for id, status := range statuses {
		b.WriteString("      <entry>\n")
		b.WriteString(fmt.Sprintf("        <key>%s</key>\n", escapeXML(id)))
		b.WriteString("        <value>\n")
		b.WriteString(fmt.Sprintf("          <VerificationStatus>%s</VerificationStatus>\n", escapeXML(status)))
		b.WriteString("        </value>\n")
		b.WriteString("      </entry>\n")
	}
	b.WriteString("    </VerificationAttributes>\n")
	b.WriteString("  </GetIdentityVerificationAttributesResult>\n")
	writeSES(w, "GetIdentityVerificationAttributes", b.String())
}

// WriteSESGetTemplate writes GetTemplate result.
func WriteSESGetTemplate(w http.ResponseWriter, name, subject, html, text string) {
	var b strings.Builder
	b.WriteString("  <GetTemplateResult>\n")
	b.WriteString("    <Template>\n")
	b.WriteString(fmt.Sprintf("      <TemplateName>%s</TemplateName>\n", escapeXML(name)))
	b.WriteString(fmt.Sprintf("      <SubjectPart>%s</SubjectPart>\n", escapeXML(subject)))
	b.WriteString(fmt.Sprintf("      <HtmlPart>%s</HtmlPart>\n", escapeXML(html)))
	b.WriteString(fmt.Sprintf("      <TextPart>%s</TextPart>\n", escapeXML(text)))
	b.WriteString("    </Template>\n")
	b.WriteString("  </GetTemplateResult>\n")
	writeSES(w, "GetTemplate", b.String())
}

// WriteSESListTemplates writes ListTemplates result.
func WriteSESListTemplates(w http.ResponseWriter, names []string) {
	var b strings.Builder
	b.WriteString("  <ListTemplatesResult>\n")
	b.WriteString("    <TemplatesMetadata>\n")
	for _, name := range names {
		b.WriteString("      <member>\n")
		b.WriteString(fmt.Sprintf("        <Name>%s</Name>\n", escapeXML(name)))
		b.WriteString("      </member>\n")
	}
	b.WriteString("    </TemplatesMetadata>\n")
	b.WriteString("  </ListTemplatesResult>\n")
	writeSES(w, "ListTemplates", b.String())
}

// WriteSESError writes an SES Query error (ses xmlns).
func WriteSESError(w http.ResponseWriter, fault Fault) {
	if fault.Status == 0 {
		fault.Status = http.StatusBadRequest
	}
	if fault.Type == "" {
		fault.Type = "Sender"
	}
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<ErrorResponse xmlns="%s">`+"\n"+
		`  <Error>`+"\n"+
		`    <Type>%s</Type>`+"\n"+
		`    <Code>%s</Code>`+"\n"+
		`    <Message>%s</Message>`+"\n"+
		`  </Error>`+"\n"+
		`  <RequestId>%s</RequestId>`+"\n"+
		`</ErrorResponse>`+"\n",
		sesXMLNS, escapeXML(fault.Type), escapeXML(fault.Code), escapeXML(fault.Message), newRequestID())
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(fault.Status)
	_, _ = w.Write([]byte(body))
}

func writeSES(w http.ResponseWriter, action, resultXML string) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?>` + "\n")
	b.WriteString(fmt.Sprintf(`<%sResponse xmlns="%s">`+"\n", action, sesXMLNS))
	b.WriteString(resultXML)
	b.WriteString("  <ResponseMetadata>\n")
	b.WriteString(fmt.Sprintf("    <RequestId>%s</RequestId>\n", newRequestID()))
	b.WriteString("  </ResponseMetadata>\n")
	b.WriteString(fmt.Sprintf("</%sResponse>\n", action))
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}
