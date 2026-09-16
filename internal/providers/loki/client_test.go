package loki

import (
	"context"
	"github.com/hachigan/hachigan/internal/observability"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestApplicationLogsMapsStreams(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"success","data":{"result":[{"stream":{"namespace":"demo","workload":"api"},"values":[["2","new"],["1","old"]]}]}}`))
	}))
	defer s.Close()
	logs, err := New(s.URL, time.Second).ApplicationLogs(context.Background(), observability.LogScope{Namespace: "demo", Workload: "api"}, time.Minute, 10)
	if err != nil || len(logs) != 2 || logs[0].Message != "new" {
		t.Fatalf("logs=%#v err=%v", logs, err)
	}
}
