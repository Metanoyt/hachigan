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

type dataSource struct {
	Name      string `json:"name"`
	UID       string `json:"uid"`
	Type      string `json:"type"`
	Access    string `json:"access"`
	URL       string `json:"url"`
	IsDefault bool   `json:"isDefault"`
}

// ProvisionDataSources upserts only Hachigan's reserved Prometheus and Loki
// datasource UIDs. Endpoints containing credentials or query parameters are
// rejected so secrets cannot be copied into Grafana provisioning requests.
func ProvisionDataSources(ctx context.Context, client *http.Client, endpoint, token, prometheusURL, lokiURL string) ([]ProvisionResult, error) {
	return provisionDataSources(ctx, client, endpoint, token, []dataSource{
		{Name: "Hachigan Prometheus", UID: "hachigan-prometheus", Type: "prometheus", Access: "proxy", URL: prometheusURL, IsDefault: true},
		{Name: "Hachigan Loki", UID: "hachigan-loki", Type: "loki", Access: "proxy", URL: lokiURL},
	})
}

func ProvisionTempoDataSource(ctx context.Context, client *http.Client, endpoint, token, tempoURL string) (ProvisionResult, error) {
	results, err := provisionDataSources(ctx, client, endpoint, token, []dataSource{{Name: "Hachigan Tempo", UID: "hachigan-tempo", Type: "tempo", Access: "proxy", URL: tempoURL}})
	if err != nil {
		return ProvisionResult{}, err
	}
	return results[0], nil
}

func provisionDataSources(ctx context.Context, client *http.Client, endpoint, token string, sources []dataSource) ([]ProvisionResult, error) {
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
	results := make([]ProvisionResult, 0, len(sources))
	for _, source := range sources {
		if _, err := httpsecurity.ValidateEndpoint(source.URL); err != nil {
			return results, fmt.Errorf("%s endpoint must be a clean URL without credentials, query, or fragment", source.Name)
		}
		payload, err := json.Marshal(source)
		if err != nil {
			return results, err
		}
		uidPath := path.Join(base.Path, "/api/datasources/uid/"+source.UID)
		checkURL := *base
		checkURL.Path = uidPath
		checkReq, err := http.NewRequestWithContext(ctx, http.MethodGet, checkURL.String(), nil)
		if err != nil {
			return results, err
		}
		checkReq.Header.Set("Authorization", "Bearer "+token)
		checkResp, err := client.Do(checkReq)
		if err != nil {
			return results, fmt.Errorf("check datasource %s: %w", source.UID, err)
		}
		status := checkResp.StatusCode
		checkResp.Body.Close()
		method, targetPath := http.MethodPost, path.Join(base.Path, "/api/datasources")
		if status == http.StatusOK {
			method, targetPath = http.MethodPut, uidPath
		} else if status != http.StatusNotFound {
			return results, fmt.Errorf("check datasource %s: Grafana returned HTTP %d", source.UID, status)
		}
		requestURL := *base
		requestURL.Path = targetPath
		req, err := http.NewRequestWithContext(ctx, method, requestURL.String(), bytes.NewReader(payload))
		if err != nil {
			return results, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return results, fmt.Errorf("provision datasource %s: %w", source.UID, err)
		}
		resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return results, fmt.Errorf("provision datasource %s: Grafana returned HTTP %d", source.UID, resp.StatusCode)
		}
		results = append(results, ProvisionResult{UID: source.UID, Status: "provisioned"})
	}
	return results, nil
}
