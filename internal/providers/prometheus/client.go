package prometheus

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hachigan/hachigan/internal/httpsecurity"
	"github.com/hachigan/hachigan/internal/observability"
)

type Profile struct {
	Name    string
	Queries map[observability.Capability]string
}

type Client struct {
	endpoint string
	http     *http.Client
	profiles []Profile
}

func New(endpoint string, timeout time.Duration) *Client {
	if endpoint == "" {
		return nil
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &Client{endpoint: strings.TrimRight(endpoint, "/"), http: httpsecurity.Client(timeout), profiles: DefaultProfiles()}
}

func DefaultProfiles() []Profile {
	return []Profile{
		{
			Name: "kubernetes-http-and-cadvisor",
			Queries: map[observability.Capability]string{
				observability.CapabilityRequestRate: `sum(rate(http_requests_total{namespace="%s",%s}[5m]))`,
				observability.CapabilityErrorRate:   `sum(rate(http_requests_total{namespace="%s",status=~"5..",%s}[5m])) / clamp_min(sum(rate(http_requests_total{namespace="%s",%s}[5m])), 1)`,
				observability.CapabilityLatencyP95:  `histogram_quantile(0.95, sum(rate(http_request_duration_seconds_bucket{namespace="%s",%s}[5m])) by (le))`,
				observability.CapabilityCPU:         `sum(rate(container_cpu_usage_seconds_total{namespace="%s",container!="",pod=~"%s.*"}[5m]))`,
				observability.CapabilityMemory:      `sum(container_memory_working_set_bytes{namespace="%s",container!="",pod=~"%s.*"})`,
			},
		},
		{
			Name: "kubernetes-cadvisor-only",
			Queries: map[observability.Capability]string{
				observability.CapabilityCPU:    `sum(rate(container_cpu_usage_seconds_total{namespace="%s",container!="",pod=~"%s.*"}[5m]))`,
				observability.CapabilityMemory: `sum(container_memory_working_set_bytes{namespace="%s",container!="",pod=~"%s.*"})`,
			},
		},
	}
}

func (c *Client) ApplicationMetrics(ctx context.Context, req observability.ApplicationRequest) ([]observability.MetricValue, string, error) {
	profile := c.selectProfile(ctx, req)
	if profile.Name == "" {
		return observability.UnavailableMetrics(fmt.Errorf("no compatible Prometheus metrics profile detected"), requiredCapabilities()...), "", nil
	}

	out := make([]observability.MetricValue, 0, len(requiredCapabilities()))
	var firstErr error
	for _, capability := range requiredCapabilities() {
		queryTemplate, ok := profile.Queries[capability]
		if !ok {
			out = append(out, observability.MetricValue{Capability: capability, Label: observability.CapabilityLabel(capability), Error: "capability not supported by selected profile"})
			continue
		}
		value, err := c.queryValue(ctx, renderQuery(queryTemplate, req, capability))
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			out = append(out, observability.MetricValue{Capability: capability, Label: observability.CapabilityLabel(capability), Error: err.Error()})
			continue
		}
		out = append(out, observability.MetricValue{Capability: capability, Label: observability.CapabilityLabel(capability), Value: value, Unit: unit(capability), Available: true})
	}
	return out, profile.Name, firstErr
}

func (c *Client) selectProfile(ctx context.Context, req observability.ApplicationRequest) Profile {
	var best Profile
	bestScore := 0
	for _, profile := range c.profiles {
		score := 0
		for capability, queryTemplate := range profile.Queries {
			if _, err := c.queryValue(ctx, renderQuery(queryTemplate, req, capability)); err == nil {
				score++
			}
		}
		if score == len(profile.Queries) && score > 0 {
			return profile
		}
		if score > bestScore {
			best, bestScore = profile, score
		}
	}
	return best
}

func (c *Client) queryValue(ctx context.Context, query string) (float64, error) {
	if _, err := httpsecurity.ValidateEndpoint(c.endpoint); err != nil {
		return 0, fmt.Errorf("invalid Prometheus endpoint: %w", err)
	}
	values := url.Values{}
	values.Set("query", query)
	requestURL := c.endpoint + "/api/v1/query?" + values.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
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
	var decoded queryResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return 0, err
	}
	if decoded.Status != "success" {
		return 0, fmt.Errorf("prometheus query failed: %s", decoded.Error)
	}
	if len(decoded.Data.Result) == 0 || len(decoded.Data.Result[0].Value) < 2 {
		return 0, fmt.Errorf("no series returned")
	}
	value, ok := decoded.Data.Result[0].Value[1].(string)
	if !ok {
		return 0, fmt.Errorf("unexpected prometheus value format")
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, err
	}
	return parsed, nil
}

type queryResponse struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Data   struct {
		Result []struct {
			Value []any `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

func renderQuery(template string, req observability.ApplicationRequest, capability observability.Capability) string {
	workloadRegex := observability.WorkloadRegex(req.Identity.Workloads)
	if workloadRegex == "" {
		workloadRegex = req.Identity.App
	}
	appSelector := fmt.Sprintf(`app_kubernetes_io_name="%s"`, req.Identity.App)
	legacySelector := fmt.Sprintf(`app="%s"`, req.Identity.App)
	selector := appSelector + "," + legacySelector
	if capability == observability.CapabilityErrorRate {
		return fmt.Sprintf(template, req.Identity.Namespace, selector, req.Identity.Namespace, selector)
	}
	if capability == observability.CapabilityCPU || capability == observability.CapabilityMemory {
		return fmt.Sprintf(template, req.Identity.Namespace, workloadRegex)
	}
	return fmt.Sprintf(template, req.Identity.Namespace, selector)
}

func requiredCapabilities() []observability.Capability {
	return []observability.Capability{observability.CapabilityRequestRate, observability.CapabilityErrorRate, observability.CapabilityLatencyP95, observability.CapabilityCPU, observability.CapabilityMemory}
}

func unit(capability observability.Capability) string {
	switch capability {
	case observability.CapabilityRequestRate:
		return "req/s"
	case observability.CapabilityErrorRate:
		return "ratio"
	case observability.CapabilityLatencyP95:
		return "s"
	case observability.CapabilityCPU:
		return "cores"
	case observability.CapabilityMemory:
		return "bytes"
	default:
		return ""
	}
}
