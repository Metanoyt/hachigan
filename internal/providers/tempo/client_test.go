package tempo

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hachigan/hachigan/internal/domain"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestApplicationTracesUsesServiceAndRange(t *testing.T) {
	start := time.Unix(100, 0).UTC()
	client := New("http://tempo.example", time.Second)
	client.http = &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/api/search" || req.URL.Query().Get("q") != `{ resource.service.name="checkout" && resource.service.namespace="shop" }` || req.URL.Query().Get("start") != "100" || req.URL.Query().Get("end") != "160" || req.URL.Query().Get("limit") != "5" {
			t.Errorf("unexpected Tempo search request: %s", req.URL.String())
		}
		body := `{"traces":[{"traceID":"abc123","rootServiceName":"checkout","rootTraceName":"GET /","startTimeUnixNano":"100000000000","durationMs":12.5}]}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: req}, nil
	})}
	traces, err := client.ApplicationTraces(context.Background(), domain.ServiceIdentity{Namespace: "shop", App: "checkout"}, domain.TimeRange{From: start, To: start.Add(time.Minute)}, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(traces) != 1 || traces[0].TraceID != "abc123" || traces[0].Operation != "GET /" || traces[0].Duration != 12500*time.Microsecond {
		t.Fatalf("traces = %#v", traces)
	}
}
