package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEndpointConfiguredTracksExplicitYAMLValues(t *testing.T) {
	tests := []struct {
		name       string
		yaml       string
		prometheus bool
		loki       bool
		grafana    bool
		tempo      bool
	}{
		{name: "omitted defaults are not configured", yaml: "namespaces: []\n"},
		{name: "explicit endpoints are configured", yaml: "observability:\n  prometheusEndpoint: http://prom.example\n  lokiEndpoint: http://loki.example\n  grafanaEndpoint: http://grafana.example\n  tempoEndpoint: http://tempo.example\n", prometheus: true, loki: true, grafana: true, tempo: true},
		{name: "empty endpoints are not configured", yaml: "observability:\n  prometheusEndpoint: ''\n  lokiEndpoint: ''\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.PrometheusConfigured != tt.prometheus || cfg.LokiConfigured != tt.loki || cfg.GrafanaConfigured != tt.grafana || cfg.TempoConfigured != tt.tempo {
				t.Fatalf("configured endpoints = (%t, %t, %t, %t), want (%t, %t, %t, %t)", cfg.PrometheusConfigured, cfg.LokiConfigured, cfg.GrafanaConfigured, cfg.TempoConfigured, tt.prometheus, tt.loki, tt.grafana, tt.tempo)
			}
		})
	}
}
