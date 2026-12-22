package queryresp

import (
	"fmt"
	"math"
	"net/http"
	"strings"
)

const rdsXMLNS = "http://rds.amazonaws.com/doc/2014-10-31/"

// WriteRDSResult wraps a JSON-shaped RDS payload as AWS Query XML.
func WriteRDSResult(w http.ResponseWriter, opName string, payload map[string]any) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?>` + "\n")
	fmt.Fprintf(&b, `<%sResponse xmlns="%s">`+"\n", opName, rdsXMLNS)
	fmt.Fprintf(&b, "  <%sResult>\n", opName)
	writeRDSXMLValue(&b, payload, 2)
	fmt.Fprintf(&b, "  </%sResult>\n", opName)
	b.WriteString("  <ResponseMetadata>\n")
	fmt.Fprintf(&b, "    <RequestId>%s</RequestId>\n", newRequestID())
	b.WriteString("  </ResponseMetadata>\n")
	fmt.Fprintf(&b, "</%sResponse>\n", opName)

	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

// WriteRDSError writes an RDS Query XML error.
func WriteRDSError(w http.ResponseWriter, status int, code, message string) {
	if status == 0 {
		status = http.StatusBadRequest
	}
	if code == "" {
		code = "InvalidParameterValue"
	}
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<ErrorResponse xmlns="%s">`+"\n"+
		`  <Error>`+"\n"+
		`    <Type>Sender</Type>`+"\n"+
		`    <Code>%s</Code>`+"\n"+
		`    <Message>%s</Message>`+"\n"+
		`  </Error>`+"\n"+
		`  <RequestId>%s</RequestId>`+"\n"+
		`</ErrorResponse>`+"\n",
		rdsXMLNS, escapeXML(code), escapeXML(message), newRequestID())
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

func writeRDSXMLValue(b *strings.Builder, v any, indent int) {
	switch val := v.(type) {
	case map[string]any:
		for k, child := range val {
			writeRDSXMLField(b, k, child, indent)
		}
	}
}

func writeRDSXMLField(b *strings.Builder, name string, v any, indent int) {
	pad := strings.Repeat("  ", indent)
	switch val := v.(type) {
	case nil:
		return
	case map[string]any:
		fmt.Fprintf(b, "%s<%s>\n", pad, name)
		writeRDSXMLValue(b, val, indent+1)
		fmt.Fprintf(b, "%s</%s>\n", pad, name)
	case []any:
		item := singularRDSName(name)
		fmt.Fprintf(b, "%s<%s>\n", pad, name)
		for _, el := range val {
			writeRDSXMLField(b, item, el, indent+1)
		}
		fmt.Fprintf(b, "%s</%s>\n", pad, name)
	case string:
		fmt.Fprintf(b, "%s<%s>%s</%s>\n", pad, name, escapeXML(val), name)
	case bool:
		fmt.Fprintf(b, "%s<%s>%t</%s>\n", pad, name, val, name)
	case float64:
		if val == math.Trunc(val) && !math.IsInf(val, 0) && !math.IsNaN(val) {
			fmt.Fprintf(b, "%s<%s>%.0f</%s>\n", pad, name, val, name)
			return
		}
		fmt.Fprintf(b, "%s<%s>%v</%s>\n", pad, name, val, name)
	case int:
		fmt.Fprintf(b, "%s<%s>%d</%s>\n", pad, name, val, name)
	default:
		fmt.Fprintf(b, "%s<%s>%s</%s>\n", pad, name, escapeXML(fmt.Sprint(val)), name)
	}
}

func singularRDSName(name string) string {
	if name == "TagList" {
		return "Tag"
	}
	if name == "EnabledCloudwatchLogsExports" || name == "TargetGroups" || name == "SessionPinningFilters" ||
		name == "DBProxies" || name == "Auth" || name == "VpcSubnetIds" || name == "VpcSecurityGroupIds" ||
		name == "Targets" || name == "DBProxyTargets" || name == "DBInstanceIdentifiers" {
		return "member"
	}
	if strings.HasSuffix(name, "ies") && len(name) > 3 {
		return name[:len(name)-3] + "y"
	}
	if strings.HasSuffix(name, "s") && len(name) > 1 {
		return name[:len(name)-1]
	}
	return name
}
