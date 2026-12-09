package grafana

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/hachigan/hachigan/internal/httpsecurity"
)

type ProvisionResult struct {
	UID    string
	Status string
}

// ProvisionDashboards creates or updates only the two reserved Hachigan UIDs.
// The supplied token is used only in the Authorization header.
func ProvisionDashboards(ctx context.Context, client *http.Client, endpoint, token string, assets map[string][]byte) ([]ProvisionResult, error) {
	base, err := httpsecurity.ValidateEndpoint(strings.TrimRight(endpoint, "/"))
	if err != nil {
		return nil, fmt.Errorf("invalid Grafana endpoint: %w", err)
	}
	if token != "" && base.Scheme != "https" && !httpsecurity.IsLoopback(base) {
		return nil, fmt.Errorf("Grafana bearer-token endpoints must use HTTPS unless they target loopback")
	}
	if client == nil {
		client = httpsecurity.Client(5 * time.Second)
	} else {
		client = secureClient(client)
	}
	results := make([]ProvisionResult, 0, 2)
	for _, entry := range []struct{ name, uid string }{
		{"cluster-overview", ClusterDashboardUID},
		{"service-golden-signals", ServiceDashboardUID},
	} {
		raw, ok := assets[entry.name]
		if !ok || !json.Valid(raw) {
			return results, fmt.Errorf("missing or invalid dashboard asset %s", entry.name)
		}
		var dashboard map[string]any
		if err := json.Unmarshal(raw, &dashboard); err != nil {
			return results, err
		}
		if dashboard["uid"] != entry.uid {
			return results, fmt.Errorf("dashboard asset %s does not use reserved UID %s", entry.name, entry.uid)
		}
		payload, err := json.Marshal(map[string]any{"dashboard": dashboard, "overwrite": true, "folderUid": ""})
		if err != nil {
			return results, err
		}
		requestURL := *base
		requestURL.Path = path.Join(base.Path, "/api/dashboards/db")
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, requestURL.String(), bytes.NewReader(payload))
		if err != nil {
			return results, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return results, fmt.Errorf("provision dashboard %s: %w", entry.uid, err)
		}
		resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return results, fmt.Errorf("provision dashboard %s: Grafana returned HTTP %d", entry.uid, resp.StatusCode)
		}
		results = append(results, ProvisionResult{UID: entry.uid, Status: "provisioned"})
	}
	return results, nil
}

func secureClient(client *http.Client) *http.Client {
	copy := *client
	copy.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &copy
}
