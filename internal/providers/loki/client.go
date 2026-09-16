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
	return &Client{endpoint: strings.TrimRight(endpoint, "/"), http: &http.Client{Timeout: timeout}}
}

func (c *Client) ApplicationLogs(ctx context.Context, scope observability.LogScope, lookback time.Duration, limit int) ([]observability.LogEntry, error) {
	if lookback <= 0 {
		lookback = 15 * time.Minute
	}
	if limit <= 0 {
		limit = 20
	}
	query := renderLogQL(scope)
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
	selectors := []string{}
	if scope.Namespace != "" {
		selectors = append(selectors, fmt.Sprintf(`namespace="%s"`, escapeLabelValue(scope.Namespace)))
	}
	if scope.Workload != "" {
		selectors = append(selectors, fmt.Sprintf(`pod=~"%s.*"`, escapeLabelValue(scope.Workload)))
	} else if scope.AppName != "" {
		selectors = append(selectors, fmt.Sprintf(`app=~"%s|.*%s.*"`, escapeLabelValue(scope.AppName), escapeLabelValue(scope.AppName)))
	}
	if len(selectors) == 0 {
		return `{}`
	}
	return "{" + strings.Join(selectors, ",") + "}"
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
				Workload:  firstNonEmpty(stream.Stream["workload"], stream.Stream["pod"], stream.Stream["app"]),
				Message:   value[1],
			})
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Timestamp.After(entries[j].Timestamp) })
	return entries
}

func escapeLabelValue(value string) string {
	return strings.ReplaceAll(value, `"`, `\"`)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
