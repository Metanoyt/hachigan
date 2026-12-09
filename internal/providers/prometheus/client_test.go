package prometheus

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

func TestApplicationMetricsMapsValuesAndSelectsProfile(t *testing.T) {
	c := New("http://prom.example", time.Second)
	c.http = &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query().Get("query")
		if strings.Contains(q, "http_requests_total") {
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("missing")), Header: make(http.Header), Request: r}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"status":"success","data":{"resultType":"vector","result":[{"value":["1","2.5"]}]}}`)), Header: make(http.Header), Request: r}, nil
	})}
	metrics, profile, err := c.ApplicationMetrics(context.Background(), observability.ApplicationRequest{Identity: domain.ServiceIdentity{Namespace: "demo", App: "api"}})
	if err != nil || profile != "kubernetes-cadvisor-only" {
		t.Fatalf("profile=%s err=%v", profile, err)
	}
	if len(metrics) != 5 || !metrics[3].Available || metrics[3].Value != 2.5 {
		t.Fatalf("metrics=%#v", metrics)
	}
}
