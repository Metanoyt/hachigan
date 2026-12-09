package istio

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hachigan/hachigan/internal/domain"
	"github.com/hachigan/hachigan/internal/httpsecurity"
	"github.com/hachigan/hachigan/internal/observability"
)

type MetricsClient struct {
	endpoint string
	http     *http.Client
}

func New(endpoint string, timeout time.Duration) *MetricsClient {
	if strings.TrimSpace(endpoint) == "" {
		return nil
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &MetricsClient{endpoint: strings.TrimRight(endpoint, "/"), http: httpsecurity.Client(timeout)}
}

// ApplicationMesh queries only Istio proxy telemetry. These values are kept
// separate from application instrumentation metrics and do not affect health.
func (c *MetricsClient) ApplicationMesh(ctx context.Context, identity domain.ServiceIdentity, _ domain.TimeRange) observability.MeshSnapshot {
	if c == nil {
		return observability.MeshSnapshot{Error: "Prometheus endpoint is not configured for Istio mesh metrics"}
	}
	selectors := fmt.Sprintf(`destination_service_namespace=%q,destination_app=%q`, identity.Namespace, identity.App)
	queries := []struct{ name, unit, query string }{
		{"Mesh request rate", "req/s", fmt.Sprintf(`sum(rate(istio_requests_total{%s}[5m]))`, selectors)},
		{"Mesh 5xx ratio", "ratio", fmt.Sprintf(`sum(rate(istio_requests_total{%s,response_code=~"5.."}[5m])) / clamp_min(sum(rate(istio_requests_total{%s}[5m])), 1)`, selectors, selectors)},
	}
	snapshot := observability.MeshSnapshot{Signals: make([]observability.MeshSignal, 0, len(queries))}
	for _, query := range queries {
		value, err := c.query(ctx, query.query)
		signal := observability.MeshSignal{Name: query.name, Unit: query.unit}
		if err != nil {
			signal.Error = err.Error()
			if snapshot.Error == "" {
				snapshot.Error = err.Error()
			}
		} else {
			signal.Value = value
			signal.Available = true
		}
		snapshot.Signals = append(snapshot.Signals, signal)
	}
	return snapshot
}

func (c *MetricsClient) query(ctx context.Context, promQL string) (float64, error) {
	if _, err := httpsecurity.ValidateEndpoint(c.endpoint); err != nil {
		return 0, fmt.Errorf("invalid Prometheus endpoint: %w", err)
	}
	endpoint, err := url.Parse(c.endpoint + "/api/v1/query")
	if err != nil {
		return 0, err
	}
	query := endpoint.Query()
	query.Set("query", promQL)
	endpoint.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return 0, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("prometheus returned HTTP %d", resp.StatusCode)
	}
	var result struct {
		Status string `json:"status"`
		Data   struct {
			Result []struct {
				Value []any `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, err
	}
	if result.Status != "success" || len(result.Data.Result) == 0 || len(result.Data.Result[0].Value) < 2 {
		return 0, fmt.Errorf("no matching Istio mesh series; verify namespace enrollment, sidecar injection, and request traffic")
	}
	value, ok := result.Data.Result[0].Value[1].(string)
	if !ok {
		return 0, fmt.Errorf("unexpected Prometheus value format")
	}
	return strconv.ParseFloat(value, 64)
}
