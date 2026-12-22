package queryresp

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

const monitoringXMLNS = "http://monitoring.amazonaws.com/doc/2010-08-01/"

// MetricSummary is one metric returned by ListMetrics.
type MetricSummary struct {
	Namespace  string
	MetricName string
	Dimensions []NamedValue
}

// MetricDatapoint is one GetMetricStatistics datapoint.
type MetricDatapoint struct {
	Timestamp   int64
	Unit        string
	Average     *float64
	Sum         *float64
	SampleCount *float64
	Minimum     *float64
	Maximum     *float64
}

// WriteMonitoringEmpty writes a CloudWatch Query success with empty Result.
func WriteMonitoringEmpty(w http.ResponseWriter, action string) {
	writeMonitoring(w, action, fmt.Sprintf("  <%sResult/>\n", action))
}

// WriteMonitoringListMetrics writes ListMetrics result.
func WriteMonitoringListMetrics(w http.ResponseWriter, metrics []MetricSummary) {
	var b strings.Builder
	b.WriteString("  <ListMetricsResult>\n")
	b.WriteString("    <Metrics>\n")
	for _, m := range metrics {
		b.WriteString("      <member>\n")
		b.WriteString(fmt.Sprintf("        <Namespace>%s</Namespace>\n", escapeXML(m.Namespace)))
		b.WriteString(fmt.Sprintf("        <MetricName>%s</MetricName>\n", escapeXML(m.MetricName)))
		if len(m.Dimensions) > 0 {
			b.WriteString("        <Dimensions>\n")
			for _, d := range m.Dimensions {
				b.WriteString("          <member>\n")
				b.WriteString(fmt.Sprintf("            <Name>%s</Name>\n", escapeXML(d.Name)))
				b.WriteString(fmt.Sprintf("            <Value>%s</Value>\n", escapeXML(d.Value)))
				b.WriteString("          </member>\n")
			}
			b.WriteString("        </Dimensions>\n")
		}
		b.WriteString("      </member>\n")
	}
	b.WriteString("    </Metrics>\n")
	b.WriteString("  </ListMetricsResult>\n")
	writeMonitoring(w, "ListMetrics", b.String())
}

// MetricDataResult is one query result from GetMetricData.
type MetricDataResult struct {
	ID         string
	Label      string
	StatusCode string
	Timestamps []int64
	Values     []float64
}

// WriteMonitoringGetMetricData writes GetMetricData result.
func WriteMonitoringGetMetricData(w http.ResponseWriter, results []MetricDataResult) {
	var b strings.Builder
	b.WriteString("  <GetMetricDataResult>\n")
	b.WriteString("    <MetricDataResults>\n")
	for _, r := range results {
		b.WriteString("      <member>\n")
		b.WriteString(fmt.Sprintf("        <Id>%s</Id>\n", escapeXML(r.ID)))
		if r.Label != "" {
			b.WriteString(fmt.Sprintf("        <Label>%s</Label>\n", escapeXML(r.Label)))
		}
		b.WriteString(fmt.Sprintf("        <StatusCode>%s</StatusCode>\n", escapeXML(r.StatusCode)))
		if len(r.Timestamps) > 0 {
			b.WriteString("        <Timestamps>\n")
			for _, ts := range r.Timestamps {
				b.WriteString(fmt.Sprintf("          <member>%s</member>\n", formatMonitoringTimestamp(ts)))
			}
			b.WriteString("        </Timestamps>\n")
		}
		if len(r.Values) > 0 {
			b.WriteString("        <Values>\n")
			for _, v := range r.Values {
				b.WriteString(fmt.Sprintf("          <member>%g</member>\n", v))
			}
			b.WriteString("        </Values>\n")
		}
		b.WriteString("      </member>\n")
	}
	b.WriteString("    </MetricDataResults>\n")
	b.WriteString("  </GetMetricDataResult>\n")
	writeMonitoring(w, "GetMetricData", b.String())
}

// WriteMonitoringGetMetricStatistics writes GetMetricStatistics result.
func WriteMonitoringGetMetricStatistics(w http.ResponseWriter, label string, datapoints []MetricDatapoint) {
	var b strings.Builder
	b.WriteString("  <GetMetricStatisticsResult>\n")
	b.WriteString(fmt.Sprintf("    <Label>%s</Label>\n", escapeXML(label)))
	b.WriteString("    <Datapoints>\n")
	for _, dp := range datapoints {
		b.WriteString("      <member>\n")
		b.WriteString(fmt.Sprintf("        <Timestamp>%s</Timestamp>\n", formatMonitoringTimestamp(dp.Timestamp)))
		b.WriteString(fmt.Sprintf("        <Unit>%s</Unit>\n", escapeXML(dp.Unit)))
		if dp.Average != nil {
			b.WriteString(fmt.Sprintf("        <Average>%g</Average>\n", *dp.Average))
		}
		if dp.Sum != nil {
			b.WriteString(fmt.Sprintf("        <Sum>%g</Sum>\n", *dp.Sum))
		}
		if dp.SampleCount != nil {
			b.WriteString(fmt.Sprintf("        <SampleCount>%g</SampleCount>\n", *dp.SampleCount))
		}
		if dp.Minimum != nil {
			b.WriteString(fmt.Sprintf("        <Minimum>%g</Minimum>\n", *dp.Minimum))
		}
		if dp.Maximum != nil {
			b.WriteString(fmt.Sprintf("        <Maximum>%g</Maximum>\n", *dp.Maximum))
		}
		b.WriteString("      </member>\n")
	}
	b.WriteString("    </Datapoints>\n")
	b.WriteString("  </GetMetricStatisticsResult>\n")
	writeMonitoring(w, "GetMetricStatistics", b.String())
}

// WriteMonitoringError writes a CloudWatch monitoring Query error.
func WriteMonitoringError(w http.ResponseWriter, fault Fault) {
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
		monitoringXMLNS, escapeXML(fault.Type), escapeXML(fault.Code), escapeXML(fault.Message), newRequestID())
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(fault.Status)
	_, _ = w.Write([]byte(body))
}

func writeMonitoring(w http.ResponseWriter, action, inner string) {
	body := fmt.Sprintf(`<?xml version="1.0"?>`+"\n"+
		`<%sResponse xmlns="%s">`+"\n"+
		`%s`+
		`  <ResponseMetadata>`+"\n"+
		`    <RequestId>%s</RequestId>`+"\n"+
		`  </ResponseMetadata>`+"\n"+
		`</%sResponse>`+"\n",
		action, monitoringXMLNS, inner, newRequestID(), action)
	w.Header().Set("Content-Type", "text/xml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

func formatMonitoringTimestamp(ms int64) string {
	return time.UnixMilli(ms).UTC().Format("2006-01-02T15:04:05.000Z")
}
