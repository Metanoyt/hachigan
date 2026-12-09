package app

import (
	"testing"

	"github.com/hachigan/hachigan/internal/config"
	"github.com/hachigan/hachigan/internal/providers/argocd"
)

func TestNewGitOpsProviderLeavesUnconfiguredIntegrationNil(t *testing.T) {
	provider := newGitOpsProvider(config.Config{})
	if provider != nil {
		t.Fatalf("expected a nil provider when ArgoCD is unconfigured, got %T", provider)
	}
}

func TestNewGitOpsProviderCreatesConfiguredIntegration(t *testing.T) {
	provider := newGitOpsProvider(config.Config{GitOps: config.GitOpsConfig{ArgoCDEndpoint: "http://127.0.0.1:8080"}})
	if provider == nil {
		t.Fatal("expected a provider when ArgoCD is configured")
	}
	if _, ok := provider.(*argocd.Client); !ok {
		t.Fatalf("expected *argocd.Client, got %T", provider)
	}
}
