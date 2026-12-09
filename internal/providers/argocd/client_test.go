package argocd

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hachigan/hachigan/internal/gitops"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestApplicationsMapsArgoCDResponse(t *testing.T) {
	var auth string
	client := New("https://argocd.example", "token", time.Second)
	client.http = &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		auth = r.Header.Get("Authorization")
		body := `{"items":[{"metadata":{"name":"api","namespace":"argocd"},"spec":{"project":"default","source":{"repoURL":"https://git.example/repo.git","path":"apps/api","targetRevision":"main"},"destination":{"server":"https://kubernetes.default.svc","namespace":"demo"}},"status":{"sync":{"status":"Synced","revision":"abc123"},"health":{"status":"Healthy"}}}]}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})}

	got, err := client.Applications(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer token" {
		t.Fatalf("auth=%q", auth)
	}
	if len(got) != 1 {
		t.Fatalf("got=%#v", got)
	}
	app := got[0]
	if app.Name != "api" || app.Project != "default" || app.Sync != gitops.SyncSynced || app.Health != gitops.HealthHealthy || app.DestinationNS != "demo" || app.Revision != "abc123" {
		t.Fatalf("app=%#v", app)
	}
}

func TestApplicationsReturnsHTTPError(t *testing.T) {
	client := New("http://argocd.example", "", time.Second)
	client.http = &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader("nope")), Header: make(http.Header), Request: r}, nil
	})}

	_, err := client.Applications(context.Background())
	if err == nil || err.Error() != "argocd returned HTTP 401" {
		t.Fatalf("err=%v", err)
	}
}

func TestApplicationsRejectsBearerTokenOverRemoteHTTP(t *testing.T) {
	client := New("http://argocd.example", "token", time.Second)
	_, err := client.Applications(context.Background())
	if err == nil || !strings.Contains(err.Error(), "must use HTTPS") {
		t.Fatalf("Applications error = %v, want HTTPS requirement", err)
	}
}
