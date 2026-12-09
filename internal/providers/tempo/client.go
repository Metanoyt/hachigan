package tempo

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

type Client struct {
	endpoint string
	http     *http.Client
}

func New(endpoint string, timeout time.Duration) *Client {
	if strings.TrimSpace(endpoint) == "" {
		return nil
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &Client{endpoint: strings.TrimRight(endpoint, "/"), http: httpsecurity.Client(timeout)}
}

func (c *Client) ApplicationTraces(ctx context.Context, identity domain.ServiceIdentity, interval domain.TimeRange, limit int) ([]observability.TraceEntry, error) {
	if _, err := httpsecurity.ValidateEndpoint(c.endpoint); err != nil {
		return nil, fmt.Errorf("invalid Tempo endpoint: %w", err)
	}
	if limit <= 0 {
		limit = 20
	}
	base, err := url.Parse(c.endpoint + "/api/search")
	if err != nil {
		return nil, err
	}
	query := base.Query()
	query.Set("q", fmt.Sprintf(`{ resource.service.name=%q && resource.service.namespace=%q }`, identity.App, identity.Namespace))
	query.Set("limit", strconv.Itoa(limit))
	if !interval.From.IsZero() {
		query.Set("start", strconv.FormatInt(interval.From.Unix(), 10))
	}
	if !interval.To.IsZero() {
		query.Set("end", strconv.FormatInt(interval.To.Unix(), 10))
	}
	base.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("tempo returned HTTP %d", resp.StatusCode)
	}
	var result searchResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	traces := make([]observability.TraceEntry, 0, len(result.Traces))
	for _, trace := range result.Traces {
		start, _ := strconv.ParseInt(trace.StartTimeUnixNano, 10, 64)
		traces = append(traces, observability.TraceEntry{TraceID: trace.TraceID, Service: trace.RootServiceName, Operation: trace.RootTraceName, Start: time.Unix(0, start), Duration: time.Duration(trace.DurationMs * float64(time.Millisecond))})
	}
	return traces, nil
}

type searchResponse struct {
	Traces []struct {
		TraceID           string  `json:"traceID"`
		RootServiceName   string  `json:"rootServiceName"`
		RootTraceName     string  `json:"rootTraceName"`
		StartTimeUnixNano string  `json:"startTimeUnixNano"`
		DurationMs        float64 `json:"durationMs"`
	} `json:"traces"`
}
