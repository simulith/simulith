package queryresp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// MetricAlarmSummary is one alarm returned by DescribeAlarms.
type MetricAlarmSummary struct {
	AlarmName                   string
	AlarmARN                    string
	AlarmDescription            string
	ActionsEnabled              bool
	OKActions                   []string
	AlarmActions                []string
	InsufficientDataActions     []string
	StateValue                  string
	StateReason                 string
	StateUpdatedMs              int64
	MetricName                  string
	Namespace                   string
	Statistic                   string
	Dimensions                  []NamedValue
	Period                      int
	EvaluationPeriods           int
	DatapointsToAlarm           int
	Threshold                   float64
	ComparisonOperator          string
	TreatMissingData            string
	Unit                        string
}

// WriteMonitoringDescribeAlarms writes DescribeAlarms result.
func WriteMonitoringDescribeAlarms(w http.ResponseWriter, alarms []MetricAlarmSummary) {
	var b strings.Builder
	b.WriteString("  <DescribeAlarmsResult>\n")
	b.WriteString("    <MetricAlarms>\n")
	for _, a := range alarms {
		writeMetricAlarmMember(&b, a)
	}
	b.WriteString("    </MetricAlarms>\n")
	b.WriteString("  </DescribeAlarmsResult>\n")
	writeMonitoring(w, "DescribeAlarms", b.String())
}

func writeMetricAlarmMember(b *strings.Builder, a MetricAlarmSummary) {
	b.WriteString("      <member>\n")
	b.WriteString(fmt.Sprintf("        <AlarmName>%s</AlarmName>\n", escapeXML(a.AlarmName)))
	b.WriteString(fmt.Sprintf("        <AlarmArn>%s</AlarmArn>\n", escapeXML(a.AlarmARN)))
	b.WriteString(fmt.Sprintf("        <AlarmDescription>%s</AlarmDescription>\n", escapeXML(a.AlarmDescription)))
	b.WriteString(fmt.Sprintf("        <ActionsEnabled>%t</ActionsEnabled>\n", a.ActionsEnabled))
	writeActionList(b, "OKActions", a.OKActions)
	writeActionList(b, "AlarmActions", a.AlarmActions)
	writeActionList(b, "InsufficientDataActions", a.InsufficientDataActions)
	b.WriteString(fmt.Sprintf("        <StateValue>%s</StateValue>\n", escapeXML(a.StateValue)))
	b.WriteString(fmt.Sprintf("        <StateReason>%s</StateReason>\n", escapeXML(a.StateReason)))
	b.WriteString(fmt.Sprintf("        <StateUpdatedTimestamp>%s</StateUpdatedTimestamp>\n", formatMonitoringTimestamp(a.StateUpdatedMs)))
	b.WriteString(fmt.Sprintf("        <MetricName>%s</MetricName>\n", escapeXML(a.MetricName)))
	b.WriteString(fmt.Sprintf("        <Namespace>%s</Namespace>\n", escapeXML(a.Namespace)))
	b.WriteString(fmt.Sprintf("        <Statistic>%s</Statistic>\n", escapeXML(a.Statistic)))
	if len(a.Dimensions) > 0 {
		b.WriteString("        <Dimensions>\n")
		for _, d := range a.Dimensions {
			b.WriteString("          <member>\n")
			b.WriteString(fmt.Sprintf("            <Name>%s</Name>\n", escapeXML(d.Name)))
			b.WriteString(fmt.Sprintf("            <Value>%s</Value>\n", escapeXML(d.Value)))
			b.WriteString("          </member>\n")
		}
		b.WriteString("        </Dimensions>\n")
	}
	b.WriteString(fmt.Sprintf("        <Period>%d</Period>\n", a.Period))
	b.WriteString(fmt.Sprintf("        <EvaluationPeriods>%d</EvaluationPeriods>\n", a.EvaluationPeriods))
	if a.DatapointsToAlarm > 0 {
		b.WriteString(fmt.Sprintf("        <DatapointsToAlarm>%d</DatapointsToAlarm>\n", a.DatapointsToAlarm))
	}
	b.WriteString(fmt.Sprintf("        <Threshold>%g</Threshold>\n", a.Threshold))
	b.WriteString(fmt.Sprintf("        <ComparisonOperator>%s</ComparisonOperator>\n", escapeXML(a.ComparisonOperator)))
	if a.TreatMissingData != "" {
		b.WriteString(fmt.Sprintf("        <TreatMissingData>%s</TreatMissingData>\n", escapeXML(a.TreatMissingData)))
	}
	if a.Unit != "" && a.Unit != "None" {
		b.WriteString(fmt.Sprintf("        <Unit>%s</Unit>\n", escapeXML(a.Unit)))
	}
	b.WriteString("      </member>\n")
}

func writeActionList(b *strings.Builder, tag string, actions []string) {
	b.WriteString(fmt.Sprintf("        <%s>\n", tag))
	for _, action := range actions {
		b.WriteString("          <member>")
		b.WriteString(escapeXML(action))
		b.WriteString("</member>\n")
	}
	b.WriteString(fmt.Sprintf("        </%s>\n", tag))
}

func ActionsFromJSON(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}
