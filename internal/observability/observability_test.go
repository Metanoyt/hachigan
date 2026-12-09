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

func TestDefaultHealthPolicyDerivesSignals(t *testing.T) {
	policy := DefaultHealthPolicy()
	tests := []struct {
		name    string
		metrics []MetricValue
		want    HealthSignal
	}{
		{name: "empty", want: SignalUnknown},
		{name: "unavailable", metrics: []MetricValue{{Capability: CapabilityErrorRate}}, want: SignalUnknown},
		{name: "ok", metrics: []MetricValue{{Capability: CapabilityErrorRate, Available: true, Value: 0.001}}, want: SignalOK},
		{name: "warning error rate", metrics: []MetricValue{{Capability: CapabilityErrorRate, Available: true, Value: policy.ErrorRateWarning}}, want: SignalWarning},
		{name: "critical error rate", metrics: []MetricValue{{Capability: CapabilityErrorRate, Available: true, Value: policy.ErrorRateCritical}}, want: SignalCritical},
		{name: "warning latency", metrics: []MetricValue{{Capability: CapabilityLatencyP95, Available: true, Value: policy.LatencyWarning}}, want: SignalWarning},
		{name: "critical latency", metrics: []MetricValue{{Capability: CapabilityLatencyP95, Available: true, Value: policy.LatencyCritical}}, want: SignalCritical},
		{name: "warning cpu", metrics: []MetricValue{{Capability: CapabilityCPU, Available: true, Value: policy.CPUWarning}}, want: SignalWarning},
		{name: "warning memory", metrics: []MetricValue{{Capability: CapabilityMemory, Available: true, Value: policy.MemoryWarning}}, want: SignalWarning},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := policy.Derive(tt.metrics); got != tt.want {
				t.Fatalf("Derive()=%s want=%s", got, tt.want)
			}
		})
	}
}
