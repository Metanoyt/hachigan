package istio

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hachigan/hachigan/internal/domain"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestMeshQueriesUseIstioLabels(t *testing.T) {
	client := New("http://prom.example", time.Second)
	seen := 0
	client.http = &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		query := req.URL.Query().Get("query")
		if !strings.Contains(query, `destination_service_namespace="shop"`) || !strings.Contains(query, `destination_app="checkout"`) {
			t.Errorf("query missing app identity: %s", query)
		}
		seen++
		body := `{"status":"success","data":{"result":[{"value":["1","2.5"]}]}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: req}, nil
	})}
	snapshot := client.ApplicationMesh(context.Background(), domain.ServiceIdentity{Namespace: "shop", App: "checkout"}, domain.RecentRange(time.Now(), time.Minute))
	if snapshot.Error != "" || len(snapshot.Signals) != 2 || !snapshot.Signals[0].Available || !snapshot.Signals[1].Available || seen != 2 {
		t.Fatalf("mesh snapshot = %#v, queries=%d", snapshot, seen)
	}
}
