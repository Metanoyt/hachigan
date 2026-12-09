package loki

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hachigan/hachigan/internal/httpsecurity"
	"github.com/hachigan/hachigan/internal/observability"
)

type Client struct {
	endpoint string
	http     *http.Client
}

func New(endpoint string, timeout time.Duration) *Client {
	if endpoint == "" {
		return nil
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &Client{endpoint: strings.TrimRight(endpoint, "/"), http: httpsecurity.Client(timeout)}
}

func (c *Client) ApplicationLogs(ctx context.Context, scope observability.LogScope, lookback time.Duration, limit int) ([]observability.LogEntry, error) {
	if lookback <= 0 {
		lookback = 15 * time.Minute
	}
	if limit <= 0 {
		limit = 20
	}

	queries := renderLogQLQueries(scope)
	var lastEntries []observability.LogEntry
	var lastErr error
	for _, query := range queries {
		entries, err := c.queryRange(ctx, query, lookback, limit)
		if err != nil {
			lastErr = err
			continue
		}
		if len(entries) > 0 {
			return entries, nil
		}
		lastEntries = entries
		lastErr = nil
	}
	return lastEntries, lastErr
}

func (c *Client) queryRange(ctx context.Context, query string, lookback time.Duration, limit int) ([]observability.LogEntry, error) {
	if _, err := httpsecurity.ValidateEndpoint(c.endpoint); err != nil {
		return nil, fmt.Errorf("invalid Loki endpoint: %w", err)
	}
	values := url.Values{}
	values.Set("query", query)
	values.Set("start", strconv.FormatInt(time.Now().Add(-lookback).UnixNano(), 10))
	values.Set("end", strconv.FormatInt(time.Now().UnixNano(), 10))
	values.Set("limit", strconv.Itoa(limit))
	values.Set("direction", "BACKWARD")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint+"/loki/api/v1/query_range?"+values.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("loki returned HTTP %d", resp.StatusCode)
	}

	var decoded queryRangeResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return nil, err
	}
	if decoded.Status != "success" {
		return nil, fmt.Errorf("loki query failed: %s", decoded.Error)
	}
	entries := mapLogs(decoded)
	if len(entries) > limit {
		entries = entries[:limit]
	}
	return entries, nil
}

type queryRangeResponse struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Data   struct {
		Result []struct {
			Stream map[string]string `json:"stream"`
			Values [][]string        `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

func renderLogQL(scope observability.LogScope) string {
	queries := renderLogQLQueries(scope)
	if len(queries) == 0 {
		return `{}`
	}
	return queries[0]
}

func renderLogQLQueries(scope observability.LogScope) []string {
	return renderSelectorQueries(selectorAlternatives(scope))
}

func selectorAlternatives(scope observability.LogScope) [][]string {
	base := []string{}
	if scope.Identity.Namespace != "" {
		base = append(base, fmt.Sprintf(`namespace="%s"`, escapeLabelValue(scope.Identity.Namespace)))
	}

	alternatives := [][]string{}
	if scope.Workload != "" {
		pattern := escapeRegexValue(scope.Workload) + ".*"
		for _, label := range []string{"workload", "pod"} {
			alternatives = append(alternatives, appendSelector(base, fmt.Sprintf(`%s=~"%s"`, label, pattern)))
		}
	} else if scope.Identity.App != "" {
		pattern := escapeRegexValue(scope.Identity.App)
		for _, label := range []string{"app_kubernetes_io_name", "app", "workload", "pod"} {
			alternatives = append(alternatives, appendSelector(base, fmt.Sprintf(`%s=~"%s|.*%s.*"`, label, pattern, pattern)))
		}
	}

	if len(alternatives) == 0 && len(base) > 0 {
		alternatives = append(alternatives, base)
	}
	return alternatives
}

func appendSelector(base []string, selector string) []string {
	out := make([]string, 0, len(base)+1)
	out = append(out, base...)
	out = append(out, selector)
	return out
}

func renderSelectorQueries(alternatives [][]string) []string {
	if len(alternatives) == 0 {
		return []string{`{}`}
	}
	queries := make([]string, 0, len(alternatives))
	for _, selectors := range alternatives {
		if len(selectors) == 0 {
			continue
		}
		queries = append(queries, "{"+strings.Join(selectors, ",")+"}")
	}
	if len(queries) == 0 {
		return []string{`{}`}
	}
	return queries
}

func mapLogs(decoded queryRangeResponse) []observability.LogEntry {
	entries := []observability.LogEntry{}
	for _, stream := range decoded.Data.Result {
		for _, value := range stream.Values {
			if len(value) < 2 {
				continue
			}
			nanos, err := strconv.ParseInt(value[0], 10, 64)
			if err != nil {
				continue
			}
			entries = append(entries, observability.LogEntry{
				Timestamp: time.Unix(0, nanos),
				Namespace: stream.Stream["namespace"],
				Workload:  firstNonEmpty(stream.Stream["workload"], stream.Stream["pod"], stream.Stream["app_kubernetes_io_name"], stream.Stream["app"], stream.Stream["container"]),
				TraceID:   firstNonEmpty(stream.Stream["trace_id"], stream.Stream["traceID"], stream.Stream["traceid"]),
				Message:   value[1],
			})
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Timestamp.After(entries[j].Timestamp) })
	return entries
}

func escapeLabelValue(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	return strings.ReplaceAll(value, `"`, `\"`)
}

func escapeRegexValue(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `.`, `\.`, `+`, `\+`, `*`, `\*`, `?`, `\?`, `(`, `\(`, `)`, `\)`, `|`, `\|`, `[`, `\[`, `]`, `\]`, `{`, `\{`, `}`, `\}`, `^`, `\^`, `$`, `\$`, `"`, `\"`)
	return replacer.Replace(value)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
