package setupstatus

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/hachigan/hachigan/internal/config"
	"github.com/hachigan/hachigan/internal/domain"
	"github.com/hachigan/hachigan/internal/providers/kubernetes"
)

type fakeInventory struct {
	snapshot kubernetes.Snapshot
	err      error
}

func (f fakeInventory) Snapshot(context.Context) (kubernetes.Snapshot, error) {
	return f.snapshot, f.err
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestCollectSeparatesConfiguredReachabilityFromDiscovery(t *testing.T) {
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/query" || r.URL.Path == "/loki/api/v1/labels" {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"status":"success"}`)), Header: make(http.Header), Request: r}, nil
		}
		if r.URL.Path != "/-/ready" && r.URL.Path != "/ready" && r.URL.Path != "/api/health" {
			t.Errorf("unexpected health path %q", r.URL.Path)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("ready")), Header: make(http.Header), Request: r}, nil
	})}

	kube := fakeInventory{
		snapshot: kubernetes.Snapshot{
			Summary:    domain.ClusterSummary{ContextName: "k3d-hachigan"},
			Namespaces: []string{"monitoring", "apps"},
			Services: []domain.Service{
				{Name: "loki", Namespace: "monitoring"},
				{Name: "grafana", Namespace: "monitoring"},
			},
			Workloads: []domain.Workload{{Name: "alloy-agent", Namespace: "monitoring"}},
		},
	}
	cfg := config.Default()
	cfg.PrometheusConfigured = true
	cfg.LokiConfigured = true
	cfg.GrafanaConfigured = true
	cfg.Observability.PrometheusEndpoint = "http://prometheus.local:9090"
	cfg.Observability.LokiEndpoint = "http://loki.local:3100"
	cfg.Observability.GrafanaEndpoint = "http://grafana.local:3000"
	report := collect(context.Background(), kube, cfg, "k3d-hachigan", httpClient)

	if report.Context != "k3d-hachigan" {
		t.Fatalf("context = %q", report.Context)
	}
	assertStatus(t, report, "Prometheus", "configured/reachable")
	if report.Components[0].QueryStatus != "configured/reachable" {
		t.Fatalf("Prometheus query status = %q", report.Components[0].QueryStatus)
	}
	if report.Components[1].QueryStatus != "configured/reachable" {
		t.Fatalf("Loki query status = %q", report.Components[1].QueryStatus)
	}
	assertStatus(t, report, "Grafana", "configured/reachable")
	assertStatus(t, report, "Loki", "configured/reachable")
	assertStatus(t, report, "Alloy", "detected/not configured")
}

func TestCollectSeparatesBackendHealthFromQueryReachability(t *testing.T) {
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		status := http.StatusOK
		body := "ready"
		if r.URL.Path == "/api/v1/query" {
			status, body = http.StatusOK, `{"status":"error","error":"bad query"}`
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})}
	cfg := config.Default()
	cfg.PrometheusConfigured = true
	component := endpointComponent(context.Background(), httpClient, "Prometheus", "http://prometheus.local", true, "/-/ready", "/api/v1/query?query=up", false, nil)
	if component.Status != "configured/reachable" || component.QueryStatus != "configured/unreachable (query rejected)" {
		t.Fatalf("health/query status not separated: %#v", component)
	}
}

func TestCollectReportsMissingAndUnknownComponents(t *testing.T) {
	cfg := config.Default()
	report := Collect(context.Background(), fakeInventory{}, cfg, "")
	for _, name := range []string{"Prometheus", "Loki", "Alloy", "Istio", "Grafana", "Tempo"} {
		assertStatus(t, report, name, "missing")
	}

	report = Collect(context.Background(), fakeInventory{err: errors.New("forbidden")}, cfg, "")
	for _, name := range []string{"Prometheus", "Loki", "Alloy", "Istio", "Grafana", "Tempo"} {
		assertStatus(t, report, name, "unknown")
	}
	if !strings.Contains(report.Inventory, "forbidden") {
		t.Fatalf("inventory diagnostic missing: %q", report.Inventory)
	}
	assertStatus(t, Collect(context.Background(), nil, cfg, ""), "Prometheus", "unknown")
}

func TestSafeEndpointHidesCredentialsAndQuery(t *testing.T) {
	got := safeEndpoint("https://user:password@example.test/prom?token=secret#fragment")
	if got != "https://example.test/prom" {
		t.Fatalf("safe endpoint = %q", got)
	}
}

func assertStatus(t *testing.T, report Report, name, want string) {
	t.Helper()
	for _, component := range report.Components {
		if component.Name == name {
			if component.Status != want {
				t.Fatalf("%s status = %q, want %q", name, component.Status, want)
			}
			return
		}
	}
	t.Fatalf("component %q missing from report", name)
}
