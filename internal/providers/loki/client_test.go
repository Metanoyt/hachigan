package loki

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hachigan/hachigan/internal/domain"
	"github.com/hachigan/hachigan/internal/observability"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestApplicationLogsMapsStreams(t *testing.T) {
	client := New("http://loki.example", time.Second)
	client.http = &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"status":"success","data":{"result":[{"stream":{"namespace":"demo","workload":"api"},"values":[["2","new"],["1","old"]]}]}}`)), Header: make(http.Header), Request: r}, nil
	})}
	logs, err := client.ApplicationLogs(context.Background(), observability.LogScope{Identity: domain.ServiceIdentity{Namespace: "demo"}, Workload: "api"}, time.Minute, 10)
	if err != nil || len(logs) != 2 || logs[0].Message != "new" {
		t.Fatalf("logs=%#v err=%v", logs, err)
	}
}

func TestApplicationLogsFallsBackAcrossCommonLabels(t *testing.T) {
	queries := []string{}
	client := New("http://loki.example", time.Second)
	client.http = &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query().Get("query")
		queries = append(queries, q)
		if strings.Contains(q, `pod=~"api.*"`) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"status":"success","data":{"result":[{"stream":{"namespace":"demo","pod":"api-123"},"values":[["2","pod log"]]}]}}`)), Header: make(http.Header), Request: r}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"status":"success","data":{"result":[]}}`)), Header: make(http.Header), Request: r}, nil
	})}

	logs, err := client.ApplicationLogs(context.Background(), observability.LogScope{Identity: domain.ServiceIdentity{Namespace: "demo"}, Workload: "api"}, time.Minute, 10)
	if err != nil {
		t.Fatalf("unexpected err=%v", err)
	}
	if len(logs) != 1 || logs[0].Message != "pod log" {
		t.Fatalf("logs=%#v", logs)
	}
	if len(queries) != 2 || !strings.Contains(queries[0], `workload=~"api.*"`) || !strings.Contains(queries[1], `pod=~"api.*"`) {
		t.Fatalf("queries=%#v", queries)
	}
}

func TestRenderLogQLQueriesUsesNarrowApplicationLabels(t *testing.T) {
	queries := renderLogQLQueries(observability.LogScope{Identity: domain.ServiceIdentity{Namespace: "demo", App: "checkout.api"}})
	want := []string{
		`{namespace="demo",app_kubernetes_io_name=~"checkout\.api|.*checkout\.api.*"}`,
		`{namespace="demo",app=~"checkout\.api|.*checkout\.api.*"}`,
		`{namespace="demo",workload=~"checkout\.api|.*checkout\.api.*"}`,
		`{namespace="demo",pod=~"checkout\.api|.*checkout\.api.*"}`,
	}
	if len(queries) != len(want) {
		t.Fatalf("queries=%#v", queries)
	}
	for i := range want {
		if queries[i] != want[i] {
			t.Fatalf("query %d=%q want %q", i, queries[i], want[i])
		}
	}
}
