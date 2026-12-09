package setupstatus

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/hachigan/hachigan/internal/config"
	"github.com/hachigan/hachigan/internal/httpsecurity"
	"github.com/hachigan/hachigan/internal/providers/kubernetes"
)

type Component struct {
	Name        string
	Status      string
	QueryStatus string
	Detail      string
}

type Report struct {
	Context    string
	Namespaces []string
	Services   []string
	Components []Component
	Inventory  string
}

type SnapshotProvider interface {
	Snapshot(context.Context) (kubernetes.Snapshot, error)
}

// Collect reads the current Kubernetes inventory and probes configured endpoints.
// It does not create or modify cluster resources.
func Collect(ctx context.Context, kube SnapshotProvider, cfg config.Config, contextName string) Report {
	return collect(ctx, kube, cfg, contextName, httpsecurity.Client(5*time.Second))
}

func collect(ctx context.Context, kube SnapshotProvider, cfg config.Config, contextName string, httpClient *http.Client) Report {
	report := Report{Context: contextName}
	var snapshot kubernetes.Snapshot
	var err error
	if kube == nil {
		err = fmt.Errorf("Kubernetes client is unavailable")
	} else {
		snapshot, err = kube.Snapshot(ctx)
	}
	if err != nil {
		report.Inventory = "unknown: " + err.Error()
	} else {
		if report.Context == "" {
			report.Context = snapshot.Summary.ContextName
		}
		report.Namespaces = snapshot.Namespaces
		for _, service := range snapshot.Services {
			report.Services = append(report.Services, service.Namespace+"/"+service.Name)
		}
	}

	detected := map[string]bool{}
	if err == nil {
		for _, service := range snapshot.Services {
			markDetected(detected, service.Name, service.Namespace)
		}
		for _, workload := range snapshot.Workloads {
			markDetected(detected, workload.Name, workload.Namespace)
		}
	}
	report.Components = []Component{
		endpointComponent(ctx, httpClient, "Prometheus", cfg.Observability.PrometheusEndpoint, cfg.PrometheusConfigured, "/-/ready", "/api/v1/query?query=up", detected["prometheus"], err),
		endpointComponent(ctx, httpClient, "Loki", cfg.Observability.LokiEndpoint, cfg.LokiConfigured, "/ready", "/loki/api/v1/labels", detected["loki"], err),
		detectedComponent("Alloy", detected["alloy"], err),
		detectedComponent("Istio", detected["istio"], err),
		endpointComponent(ctx, httpClient, "Grafana", cfg.Observability.GrafanaEndpoint, cfg.GrafanaConfigured, "/api/health", "", detected["grafana"], err),
		endpointComponent(ctx, httpClient, "Tempo", cfg.Observability.TempoEndpoint, cfg.TempoConfigured, "/ready", "", detected["tempo"], err),
	}
	return report
}

func markDetected(found map[string]bool, names ...string) {
	for _, name := range names {
		name = strings.ToLower(name)
		for _, component := range []string{"prometheus", "loki", "alloy", "istio", "istiod", "ztunnel", "grafana", "tempo"} {
			if strings.Contains(name, component) {
				found[component] = true
			}
		}
	}
}

func endpointComponent(ctx context.Context, httpClient *http.Client, name, endpoint string, configured bool, healthPath, queryPath string, detected bool, inventoryErr error) Component {
	if configured {
		component := Component{Name: name, Status: probe(ctx, httpClient, endpoint, healthPath), Detail: safeEndpoint(endpoint)}
		if queryPath != "" {
			component.QueryStatus = probeQuery(ctx, httpClient, endpoint, queryPath)
		}
		return component
	}
	if detected {
		return Component{Name: name, Status: "detected/not configured"}
	}
	if inventoryErr != nil {
		return Component{Name: name, Status: "unknown"}
	}
	return Component{Name: name, Status: "missing"}
}

func probeQuery(ctx context.Context, httpClient *http.Client, endpoint, queryPath string) string {
	parsed, err := httpsecurity.ValidateEndpoint(endpoint)
	if err != nil {
		return "configured/unreachable"
	}
	queryURL, err := url.Parse(queryPath)
	if err != nil {
		return "configured/unreachable"
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + queryURL.Path
	parsed.RawQuery = queryURL.RawQuery
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "configured/unreachable"
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "configured/unreachable"
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Sprintf("configured/unreachable (HTTP %d)", resp.StatusCode)
	}
	var payload struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil || payload.Status != "success" {
		return "configured/unreachable (query rejected)"
	}
	return "configured/reachable"
}

func safeEndpoint(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return "configured endpoint"
	}
	parsed.User = nil
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String()
}

func detectedComponent(name string, detected bool, inventoryErr error) Component {
	if detected {
		return Component{Name: name, Status: "detected/not configured"}
	}
	if inventoryErr != nil {
		return Component{Name: name, Status: "unknown"}
	}
	return Component{Name: name, Status: "missing"}
}

func probe(ctx context.Context, httpClient *http.Client, endpoint, healthPath string) string {
	parsed, err := httpsecurity.ValidateEndpoint(endpoint)
	if err != nil {
		return "configured/unreachable"
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + healthPath
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "configured/unreachable"
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "configured/unreachable"
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return "configured/reachable"
	}
	return fmt.Sprintf("configured/unreachable (HTTP %d)", resp.StatusCode)
}

func (r Report) WriteTo(w interface{ Write([]byte) (int, error) }) {
	if r.Context == "" {
		fmt.Fprintln(w, "Kubernetes context: unknown")
	} else {
		fmt.Fprintf(w, "Kubernetes context: %s\n", r.Context)
	}
	if r.Inventory != "" {
		fmt.Fprintf(w, "Inventory: %s\n", r.Inventory)
	} else {
		namespaces := append([]string(nil), r.Namespaces...)
		services := append([]string(nil), r.Services...)
		sort.Strings(namespaces)
		sort.Strings(services)
		fmt.Fprintf(w, "Namespaces (%d): %s\n", len(namespaces), strings.Join(namespaces, ", "))
		fmt.Fprintf(w, "Services (%d): %s\n", len(services), strings.Join(services, ", "))
	}
	fmt.Fprintln(w, "Observability:")
	for _, component := range r.Components {
		if component.Detail != "" {
			fmt.Fprintf(w, "  %s: %s (%s)\n", component.Name, component.Status, component.Detail)
		} else {
			fmt.Fprintf(w, "  %s: %s\n", component.Name, component.Status)
		}
		if component.QueryStatus != "" {
			fmt.Fprintf(w, "    Read/query: %s\n", component.QueryStatus)
		}
	}
}
