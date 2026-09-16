package observability

import (
	"context"
	"github.com/hachigan/hachigan/internal/domain"
	"testing"
	"time"
)

type metricsStub struct{}

func (metricsStub) ApplicationMetrics(context.Context, ApplicationRequest) ([]MetricValue, string, error) {
	return []MetricValue{{Capability: CapabilityErrorRate, Available: true, Value: .08}}, "test", nil
}

type logsStub struct{}

func (logsStub) ApplicationLogs(context.Context, LogScope, time.Duration, int) ([]LogEntry, error) {
	return []LogEntry{{Message: "ok"}}, nil
}

func TestServiceKeepsInfrastructureAndOperationalHealthSeparate(t *testing.T) {
	app := domain.Application{Name: "checkout", Namespace: "demo", Health: domain.HealthOK}
	s := NewService(metricsStub{}, logsStub{}, time.Minute).ApplicationSnapshot(context.Background(), app)
	if s.InfrastructureHealth != domain.HealthOK || s.OperationalHealth != SignalCritical {
		t.Fatalf("unexpected health: %#v", s)
	}
	if !s.MetricsAvailable || !s.LogsAvailable || len(s.Logs) != 1 {
		t.Fatalf("unexpected availability: %#v", s)
	}
}
