package grafana

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hachigan/hachigan/internal/domain"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestServiceDashboardURLPreservesPrefixAndContext(t *testing.T) {
	got, err := url.Parse(ServiceDashboardURL("https://grafana.example/grafana/", "shop team", "checkout/api", time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	from, fromErr := strconv.ParseInt(got.Query().Get("from"), 10, 64)
	to, toErr := strconv.ParseInt(got.Query().Get("to"), 10, 64)
	if got.Path != "/grafana/d/"+ServiceDashboardUID || got.Query().Get("var-namespace") != "shop team" || got.Query().Get("var-app") != "checkout/api" || fromErr != nil || toErr != nil || to-from != int64(time.Hour/time.Millisecond) {
		t.Fatalf("unexpected dashboard URL: %s", got)
	}
}

func TestLogsExploreURLIncludesSelectorAndRange(t *testing.T) {
	got, err := url.Parse(LogsExploreURL("https://grafana.example/grafana", "shop", "checkout", 30*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	var panes map[string]struct {
		Datasource string `json:"datasource"`
		Queries    []struct {
			Expr       string            `json:"expr"`
			Datasource map[string]string `json:"datasource"`
		} `json:"queries"`
		Range struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"range"`
	}
	if got.Path != "/grafana/explore" || got.Query().Get("schemaVersion") != "1" || json.Unmarshal([]byte(got.Query().Get("panes")), &panes) != nil || panes["A"].Datasource != "hachigan-loki" || len(panes["A"].Queries) != 1 || panes["A"].Queries[0].Datasource["uid"] != "hachigan-loki" || panes["A"].Queries[0].Expr != `{namespace="shop",app="checkout"}` || panes["A"].Range.From == "" || panes["A"].Range.To == "" {
		t.Fatalf("unexpected Explore URL: %s state=%#v", got, panes)
	}
}

func TestTraceExploreURLCarriesTempoQueryAndIdentity(t *testing.T) {
	identity := domain.ServiceIdentity{Namespace: "shop", App: "checkout"}
	interval := domain.TimeRange{From: time.Unix(100, 0), To: time.Unix(160, 0)}
	got, err := url.Parse(TracesExploreURL("https://grafana.example/grafana", identity, interval))
	if err != nil {
		t.Fatal(err)
	}
	var panes map[string]struct {
		Datasource string `json:"datasource"`
		Queries    []struct {
			QueryType  string            `json:"queryType"`
			Query      string            `json:"query"`
			Datasource map[string]string `json:"datasource"`
		} `json:"queries"`
	}
	if got.Path != "/grafana/explore" || json.Unmarshal([]byte(got.Query().Get("panes")), &panes) != nil || panes["A"].Datasource != "hachigan-tempo" || len(panes["A"].Queries) != 1 || panes["A"].Queries[0].Datasource["uid"] != "hachigan-tempo" || panes["A"].Queries[0].QueryType != "traceql" || !strings.Contains(panes["A"].Queries[0].Query, `"checkout"`) || !strings.Contains(panes["A"].Queries[0].Query, `"shop"`) {
		t.Fatalf("unexpected TraceQL Explore URL: %s state=%#v", got, panes)
	}
}

func TestProvisionDashboardsUsesReservedUIDsAndBearerToken(t *testing.T) {
	assets := map[string][]byte{
		"cluster-overview":       []byte(`{"uid":"hachigan-cluster-overview","title":"Hachigan Cluster"}`),
		"service-golden-signals": []byte(`{"uid":"hachigan-service-golden-signals","title":"Hachigan Service"}`),
	}
	seen := map[string]bool{}
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/grafana/api/dashboards/db" || r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("unexpected API request: %s %s auth=%q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		var payload struct {
			Dashboard map[string]any `json:"dashboard"`
			Overwrite bool           `json:"overwrite"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		uid, _ := payload.Dashboard["uid"].(string)
		seen[uid] = payload.Overwrite
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"status":"success"}`)), Header: make(http.Header), Request: r}, nil
	})}
	ctx := context.Background()
	results, err := ProvisionDashboards(ctx, client, "https://grafana.example/grafana", "secret", assets)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || !seen[ClusterDashboardUID] || !seen[ServiceDashboardUID] {
		t.Fatalf("results=%#v seen=%#v", results, seen)
	}
}

func TestProvisionDataSourcesUsesOnlyHachiganUIDs(t *testing.T) {
	seen := map[string]string{}
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("authorization header = %q", r.Header.Get("Authorization"))
		}
		if r.Method == http.MethodGet {
			if !strings.Contains(r.URL.Path, "/api/datasources/uid/") {
				t.Errorf("datasource lookup path = %q", r.URL.Path)
			}
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("{}")), Header: make(http.Header), Request: r}, nil
		}
		if r.Method != http.MethodPost || r.URL.Path != "/grafana/api/datasources" {
			t.Errorf("unexpected datasource write: %s %s", r.Method, r.URL.Path)
		}
		var source struct {
			UID  string `json:"uid"`
			URL  string `json:"url"`
			Type string `json:"type"`
		}
		if err := json.NewDecoder(r.Body).Decode(&source); err != nil {
			t.Error(err)
		}
		seen[source.UID] = source.Type + " " + source.URL
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"message":"success"}`)), Header: make(http.Header), Request: r}, nil
	})}
	results, err := ProvisionDataSources(context.Background(), client, "https://grafana.example/grafana", "secret", "http://prom.example:9090", "http://loki.example:3100")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || seen["hachigan-prometheus"] != "prometheus http://prom.example:9090" || seen["hachigan-loki"] != "loki http://loki.example:3100" {
		t.Fatalf("results=%#v seen=%#v", results, seen)
	}
}

func TestProvisionDataSourcesRejectsCredentialBearingURL(t *testing.T) {
	_, err := ProvisionDataSources(context.Background(), &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("request should not be sent")
		return nil, nil
	})}, "https://grafana.example", "secret", "http://user:password@prom.example", "http://loki.example")
	if err == nil || !strings.Contains(err.Error(), "clean URL") {
		t.Fatalf("error = %v, want credential URL rejection", err)
	}
}
