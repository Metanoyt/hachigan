package grafana

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hachigan/hachigan/internal/domain"
)

const ServiceDashboardUID = "hachigan-service-golden-signals"
const ClusterDashboardUID = "hachigan-cluster-overview"

// ServiceDashboardURL builds a dashboard link while preserving service identity
// and a bounded time range in Grafana's standard dashboard URL parameters.
func ServiceDashboardURL(endpoint, namespace, service string, lookback time.Duration) string {
	return dashboardURL(endpoint, ServiceDashboardUID, namespace, service, lookback)
}

func ApplicationDashboardURL(endpoint string, identity domain.ServiceIdentity, interval domain.TimeRange) string {
	return dashboardURLWithRange(endpoint, ServiceDashboardUID, identity.Namespace, identity.App, interval)
}

func ClusterDashboardURL(endpoint string, lookback time.Duration) string {
	return dashboardURL(endpoint, ClusterDashboardUID, "", "", lookback)
}

// LogsExploreURL opens Grafana Explore on the Hachigan Loki datasource with a
// namespace and application label selector plus a bounded time range.
func LogsExploreURL(endpoint, namespace, service string, lookback time.Duration) string {
	selector := fmt.Sprintf(`{namespace=%q`, namespace)
	if service != "" {
		selector += fmt.Sprintf(`,app=%q`, service)
	}
	selector += "}"
	return exploreURL(endpoint, "hachigan-loki", "loki", map[string]any{"refId": "A", "expr": selector}, domain.RecentRange(time.Now(), lookback))
}

func LogsExploreURLForIdentity(endpoint string, identity domain.ServiceIdentity, interval domain.TimeRange) string {
	selector := fmt.Sprintf(`{namespace=%q`, identity.Namespace)
	if identity.App != "" {
		selector += fmt.Sprintf(`,app=%q`, identity.App)
	}
	selector += "}"
	return exploreURL(endpoint, "hachigan-loki", "loki", map[string]any{"refId": "A", "expr": selector}, interval)
}

func TracesExploreURL(endpoint string, identity domain.ServiceIdentity, interval domain.TimeRange) string {
	return traceExploreURL(endpoint, fmt.Sprintf(`{ resource.service.name=%q && resource.service.namespace=%q }`, identity.App, identity.Namespace), interval)
}

func TraceIDExploreURL(endpoint, traceID string, interval domain.TimeRange) string {
	return traceExploreURL(endpoint, traceID, interval)
}

func traceExploreURL(endpoint, queryText string, interval domain.TimeRange) string {
	return exploreURL(endpoint, "hachigan-tempo", "tempo", map[string]any{"refId": "A", "queryType": "traceql", "query": queryText}, interval)
}

func exploreURL(endpoint, uid, datasourceType string, query map[string]any, interval domain.TimeRange) string {
	base, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return ""
	}
	if interval.From.IsZero() || interval.To.IsZero() {
		interval = domain.RecentRange(time.Now(), time.Hour)
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/explore"
	query["datasource"] = map[string]string{"uid": uid, "type": datasourceType}
	state := map[string]any{
		"A": map[string]any{
			"datasource": uid,
			"queries":    []any{query},
			"range": map[string]string{
				"from": strconv.FormatInt(interval.From.UnixMilli(), 10),
				"to":   strconv.FormatInt(interval.To.UnixMilli(), 10),
			},
		},
	}
	encoded, _ := json.Marshal(state)
	params := base.Query()
	params.Set("panes", string(encoded))
	params.Set("schemaVersion", "1")
	params.Set("orgId", "1")
	base.RawQuery = params.Encode()
	return base.String()
}

func dashboardURL(endpoint, uid, namespace, service string, lookback time.Duration) string {
	base, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return ""
	}
	return dashboardURLWithRange(endpoint, uid, namespace, service, domain.RecentRange(time.Now(), lookback))
}

func dashboardURLWithRange(endpoint, uid, namespace, app string, interval domain.TimeRange) string {
	base, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return ""
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/d/" + uid
	query := base.Query()
	if namespace != "" {
		query.Set("var-namespace", namespace)
	}
	if app != "" {
		query.Set("var-app", app)
	}
	if interval.From.IsZero() || interval.To.IsZero() {
		interval = domain.RecentRange(time.Now(), time.Hour)
	}
	query.Set("from", strconv.FormatInt(interval.From.UnixMilli(), 10))
	query.Set("to", strconv.FormatInt(interval.To.UnixMilli(), 10))
	base.RawQuery = query.Encode()
	return base.String()
}
