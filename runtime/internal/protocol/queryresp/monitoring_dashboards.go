package queryresp

import (
	"fmt"
	"net/http"
	"strings"
)

// DashboardSummary is one dashboard returned by ListDashboards.
type DashboardSummary struct {
	DashboardName  string
	DashboardARN   string
	LastModifiedMs int64
	Size           int
}

// DashboardDetail is returned by GetDashboard.
type DashboardDetail struct {
	DashboardName  string
	DashboardARN   string
	DashboardBody  string
	LastModifiedMs int64
}

// WriteMonitoringGetDashboard writes GetDashboard result.
func WriteMonitoringGetDashboard(w http.ResponseWriter, dashboard DashboardDetail) {
	var b strings.Builder
	b.WriteString("  <GetDashboardResult>\n")
	b.WriteString(fmt.Sprintf("    <DashboardArn>%s</DashboardArn>\n", escapeXML(dashboard.DashboardARN)))
	b.WriteString(fmt.Sprintf("    <DashboardBody>%s</DashboardBody>\n", escapeXML(dashboard.DashboardBody)))
	b.WriteString(fmt.Sprintf("    <DashboardName>%s</DashboardName>\n", escapeXML(dashboard.DashboardName)))
	b.WriteString(fmt.Sprintf("    <LastModified>%s</LastModified>\n", formatMonitoringTimestamp(dashboard.LastModifiedMs)))
	b.WriteString("  </GetDashboardResult>\n")
	writeMonitoring(w, "GetDashboard", b.String())
}

// WriteMonitoringListDashboards writes ListDashboards result.
func WriteMonitoringListDashboards(w http.ResponseWriter, dashboards []DashboardSummary) {
	var b strings.Builder
	b.WriteString("  <ListDashboardsResult>\n")
	b.WriteString("    <DashboardEntries>\n")
	for _, d := range dashboards {
		b.WriteString("      <member>\n")
		b.WriteString(fmt.Sprintf("        <DashboardName>%s</DashboardName>\n", escapeXML(d.DashboardName)))
		b.WriteString(fmt.Sprintf("        <DashboardArn>%s</DashboardArn>\n", escapeXML(d.DashboardARN)))
		b.WriteString(fmt.Sprintf("        <LastModified>%s</LastModified>\n", formatMonitoringTimestamp(d.LastModifiedMs)))
		b.WriteString(fmt.Sprintf("        <Size>%d</Size>\n", d.Size))
		b.WriteString("      </member>\n")
	}
	b.WriteString("    </DashboardEntries>\n")
	b.WriteString("  </ListDashboardsResult>\n")
	writeMonitoring(w, "ListDashboards", b.String())
}
