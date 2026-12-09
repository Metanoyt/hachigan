package argocd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/hachigan/hachigan/internal/gitops"
	"github.com/hachigan/hachigan/internal/httpsecurity"
)

type Client struct {
	endpoint string
	token    string
	http     *http.Client
}

func New(endpoint, token string, timeout time.Duration) *Client {
	if endpoint == "" {
		return nil
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &Client{endpoint: strings.TrimRight(endpoint, "/"), token: token, http: httpsecurity.Client(timeout)}
}

func (c *Client) Applications(ctx context.Context) ([]gitops.Application, error) {
	endpoint, err := httpsecurity.ValidateEndpoint(c.endpoint)
	if err != nil {
		return nil, fmt.Errorf("invalid ArgoCD endpoint: %w", err)
	}
	if c.token != "" && endpoint.Scheme != "https" && !httpsecurity.IsLoopback(endpoint) {
		return nil, fmt.Errorf("ArgoCD bearer-token endpoints must use HTTPS unless they target loopback")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint+"/api/v1/applications", nil)
	if err != nil {
		return nil, err
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("argocd returned HTTP %d", resp.StatusCode)
	}

	var decoded applicationListResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return nil, err
	}
	out := make([]gitops.Application, 0, len(decoded.Items))
	for _, item := range decoded.Items {
		out = append(out, mapApplication(item))
	}
	return out, nil
}

type applicationListResponse struct {
	Items []applicationResponse `json:"items"`
}

type applicationResponse struct {
	Metadata struct {
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
	} `json:"metadata"`
	Spec struct {
		Project string `json:"project"`
		Source  struct {
			RepoURL        string `json:"repoURL"`
			Path           string `json:"path"`
			TargetRevision string `json:"targetRevision"`
		} `json:"source"`
		Sources []struct {
			RepoURL        string `json:"repoURL"`
			Path           string `json:"path"`
			TargetRevision string `json:"targetRevision"`
		} `json:"sources"`
		Destination struct {
			Server    string `json:"server"`
			Namespace string `json:"namespace"`
		} `json:"destination"`
	} `json:"spec"`
	Status struct {
		Sync struct {
			Status   string `json:"status"`
			Revision string `json:"revision"`
		} `json:"sync"`
		Health struct {
			Status string `json:"status"`
		} `json:"health"`
	} `json:"status"`
}

func mapApplication(item applicationResponse) gitops.Application {
	repo, path, target := sourceFields(item)
	return gitops.Application{
		Name:              item.Metadata.Name,
		Namespace:         item.Metadata.Namespace,
		Project:           item.Spec.Project,
		Sync:              normalizeSync(item.Status.Sync.Status),
		Health:            normalizeHealth(item.Status.Health.Status),
		Repository:        repo,
		Path:              path,
		TargetRevision:    target,
		Revision:          item.Status.Sync.Revision,
		DestinationServer: item.Spec.Destination.Server,
		DestinationNS:     item.Spec.Destination.Namespace,
	}
}

func sourceFields(item applicationResponse) (string, string, string) {
	if item.Spec.Source.RepoURL != "" || item.Spec.Source.Path != "" || item.Spec.Source.TargetRevision != "" {
		return item.Spec.Source.RepoURL, item.Spec.Source.Path, item.Spec.Source.TargetRevision
	}
	if len(item.Spec.Sources) == 0 {
		return "", "", ""
	}
	source := item.Spec.Sources[0]
	return source.RepoURL, source.Path, source.TargetRevision
}

func normalizeSync(status string) gitops.SyncStatus {
	switch gitops.SyncStatus(status) {
	case gitops.SyncSynced, gitops.SyncOutOfSync:
		return gitops.SyncStatus(status)
	default:
		return gitops.SyncUnknown
	}
}

func normalizeHealth(status string) gitops.HealthStatus {
	switch gitops.HealthStatus(status) {
	case gitops.HealthHealthy, gitops.HealthProgressing, gitops.HealthDegraded, gitops.HealthSuspended, gitops.HealthMissing:
		return gitops.HealthStatus(status)
	default:
		return gitops.HealthUnknown
	}
}

var _ gitops.Provider = (*Client)(nil)
