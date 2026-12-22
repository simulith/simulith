package monitoring

import (
	"net/url"
	"strings"
)

func parsePutDashboard(values url.Values) (name, body string, err error) {
	name = strings.TrimSpace(values.Get("DashboardName"))
	if name == "" {
		return "", "", errValidation("DashboardName is required")
	}
	body = values.Get("DashboardBody")
	if strings.TrimSpace(body) == "" {
		return "", "", errValidation("DashboardBody is required")
	}
	return name, body, nil
}

func parseGetDashboardName(values url.Values) (string, error) {
	name := strings.TrimSpace(values.Get("DashboardName"))
	if name == "" {
		return "", errValidation("DashboardName is required")
	}
	return name, nil
}

func parseListDashboardsPrefix(values url.Values) string {
	return strings.TrimSpace(values.Get("DashboardNamePrefix"))
}

func parseDeleteDashboardNames(values url.Values) ([]string, error) {
	names := memberValues(values, "DashboardNames")
	if len(names) == 0 {
		return nil, errValidation("DashboardNames is required")
	}
	return names, nil
}
