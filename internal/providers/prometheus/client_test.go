package prometheus

import (
	"context"
	"github.com/hachigan/hachigan/internal/observability"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestApplicationMetricsMapsValuesAndSelectsProfile(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		if strings.Contains(q, "http_requests_total") {
			http.Error(w, "missing", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[{"value":["1","2.5"]}]}}`))
	}))
	defer s.Close()
	c := New(s.URL, time.Second)
	metrics, profile, err := c.ApplicationMetrics(context.Background(), observability.ApplicationRequest{Namespace: "demo", Name: "api"})
	if err != nil || profile != "kubernetes-cadvisor-only" {
		t.Fatalf("profile=%s err=%v", profile, err)
	}
	if len(metrics) != 5 || !metrics[3].Available || metrics[3].Value != 2.5 {
		t.Fatalf("metrics=%#v", metrics)
	}
}
