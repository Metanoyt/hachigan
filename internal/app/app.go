package app

import (
	"context"

	"github.com/hachigan/hachigan/internal/config"
	"github.com/hachigan/hachigan/internal/gitops"
	"github.com/hachigan/hachigan/internal/observability"
	"github.com/hachigan/hachigan/internal/operations"
	"github.com/hachigan/hachigan/internal/orchestrator"
	"github.com/hachigan/hachigan/internal/providers/argocd"
	"github.com/hachigan/hachigan/internal/providers/istio"
	"github.com/hachigan/hachigan/internal/providers/kubernetes"
	"github.com/hachigan/hachigan/internal/providers/loki"
	"github.com/hachigan/hachigan/internal/providers/prometheus"
	"github.com/hachigan/hachigan/internal/providers/tempo"
	"github.com/hachigan/hachigan/internal/tui"
)

func New(_ context.Context, cfg config.Config) (tui.Model, error) {
	kubeProvider, err := kubernetes.New(cfg)
	if err != nil {
		return tui.Model{}, err
	}
	metricsProvider := prometheus.New(cfg.Observability.PrometheusEndpoint, cfg.Observability.RequestTimeout)
	logsProvider := loki.New(cfg.Observability.LokiEndpoint, cfg.Observability.RequestTimeout)
	tracesProvider := tempo.New(cfg.Observability.TempoEndpoint, cfg.Observability.RequestTimeout)
	var providers []any
	if tracesProvider != nil {
		providers = append(providers, tracesProvider)
	}
	if cfg.PrometheusConfigured {
		providers = append(providers, istio.New(cfg.Observability.PrometheusEndpoint, cfg.Observability.RequestTimeout))
	}
	obs := observability.NewService(metricsProvider, logsProvider, cfg.Observability.LogLookback, providers...)
	ops := operations.NewService(kubeProvider)
	gitopsService := gitops.NewService(newGitOpsProvider(cfg))
	orch := orchestrator.NewFull(kubeProvider, obs, ops, gitopsService)
	return tui.New(orch, cfg.RefreshInterval, cfg.Observability.GrafanaEndpoint), nil
}

func newGitOpsProvider(cfg config.Config) gitops.Provider {
	if cfg.GitOps.ArgoCDEndpoint == "" {
		return nil
	}
	return argocd.New(cfg.GitOps.ArgoCDEndpoint, cfg.GitOps.ArgoCDToken, cfg.GitOps.RequestTimeout)
}
