package screens

import (
	"strings"
	"testing"
	"time"

	"github.com/hachigan/hachigan/internal/domain"
	"github.com/hachigan/hachigan/internal/observability"
	"github.com/hachigan/hachigan/internal/orchestrator"
)

func TestApplicationDetailDistinguishesEmptyDataFromUnavailableProviders(t *testing.T) {
	view := orchestrator.ApplicationDetailView{
		Application: domain.Application{Name: "checkout", Namespace: "shop"},
		Observability: observability.Snapshot{
			MetricsAvailable: true,
			LogsAvailable:    true,
			Lookback:         15 * time.Minute,
		},
	}
	rendered := ApplicationDetail(view, 0, "")
	if !strings.Contains(rendered, "query succeeded, but no supported application metric series") || !strings.Contains(rendered, "no matching entries in the last 15m0s") {
		t.Fatalf("empty provider results were not explained:\n%s", rendered)
	}
	view.Observability.MetricsAvailable = false
	view.Observability.LogsAvailable = false
	view.Observability.MetricsError = "Prometheus unavailable"
	view.Observability.LogsError = "Loki unavailable"
	rendered = ApplicationDetail(view, 0, "")
	if !strings.Contains(rendered, "Prometheus unavailable") || !strings.Contains(rendered, "Loki unavailable") || !strings.Contains(rendered, "Recent Logs: unavailable") {
		t.Fatalf("unavailable providers were not explained:\n%s", rendered)
	}
}
