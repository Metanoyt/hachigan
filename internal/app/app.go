package app

import (
	"context"

	"github.com/hachigan/hachigan/internal/config"
	"github.com/hachigan/hachigan/internal/observability"
	"github.com/hachigan/hachigan/internal/orchestrator"
	"github.com/hachigan/hachigan/internal/providers/kubernetes"
	"github.com/hachigan/hachigan/internal/providers/loki"
	"github.com/hachigan/hachigan/internal/providers/prometheus"
	"github.com/hachigan/hachigan/internal/tui"
)

func New(_ context.Context, cfg config.Config) (tui.Model, error) {
	kubeProvider, err := kubernetes.New(cfg)
	if err != nil {
		return tui.Model{}, err
	}
	metricsProvider := prometheus.New(cfg.Observability.PrometheusEndpoint, cfg.Observability.RequestTimeout)
	logsProvider := loki.New(cfg.Observability.LokiEndpoint, cfg.Observability.RequestTimeout)
	obs := observability.NewService(metricsProvider, logsProvider, cfg.Observability.LogLookback)
	orch := orchestrator.New(kubeProvider, obs)
	return tui.New(orch, cfg.RefreshInterval), nil
}
