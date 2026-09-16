package observability

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hachigan/hachigan/internal/domain"
)

type Capability string

const (
	CapabilityRequestRate Capability = "request_rate"
	CapabilityErrorRate   Capability = "error_rate"
	CapabilityLatencyP95  Capability = "latency_p95"
	CapabilityCPU         Capability = "cpu"
	CapabilityMemory      Capability = "memory"
)

type HealthSignal string

const (
	SignalOK          HealthSignal = "ok"
	SignalWarning     HealthSignal = "warning"
	SignalCritical    HealthSignal = "critical"
	SignalUnknown     HealthSignal = "unknown"
	SignalUnavailable HealthSignal = "unavailable"
)

type MetricValue struct {
	Capability Capability
	Label      string
	Value      float64
	Unit       string
	Available  bool
	Error      string
}

type LogEntry struct {
	Timestamp time.Time
	Namespace string
	Workload  string
	Message   string
}

type LogScope struct {
	Namespace string
	AppName   string
	Workload  string
}

type ApplicationRequest struct {
	Namespace string
	Name      string
	Workloads []domain.WorkloadRef
	Services  []domain.ServiceRef
	Lookback  time.Duration
	Limit     int
}

type Snapshot struct {
	InfrastructureHealth domain.HealthStatus
	OperationalHealth    HealthSignal
	Metrics              []MetricValue
	Logs                 []LogEntry
	Profile              string
	MetricsAvailable     bool
	LogsAvailable        bool
	MetricsError         string
	LogsError            string
	Lookback             time.Duration
}

type Overview struct {
	OperationalHealth HealthSignal
	MetricsAvailable  bool
	LogsAvailable     bool
	Profile           string
	MetricsError      string
	LogsError         string
}

type MetricsProvider interface {
	ApplicationMetrics(ctx context.Context, req ApplicationRequest) ([]MetricValue, string, error)
}

type LogsProvider interface {
	ApplicationLogs(ctx context.Context, scope LogScope, lookback time.Duration, limit int) ([]LogEntry, error)
}

type Service struct {
	metrics  MetricsProvider
	logs     LogsProvider
	lookback time.Duration
	limit    int
}

func NewService(metrics MetricsProvider, logs LogsProvider, lookback time.Duration) Service {
	if lookback <= 0 {
		lookback = 15 * time.Minute
	}
	return Service{metrics: metrics, logs: logs, lookback: lookback, limit: 20}
}

func (s Service) Enabled() bool {
	return s.metrics != nil || s.logs != nil
}

func (s Service) ApplicationSnapshot(ctx context.Context, app domain.Application) Snapshot {
	req := ApplicationRequest{Namespace: app.Namespace, Name: app.Name, Workloads: app.Workloads, Services: app.Services, Lookback: s.lookback, Limit: s.limit}
	snapshot := Snapshot{InfrastructureHealth: app.Health, OperationalHealth: SignalUnavailable, Lookback: s.lookback}

	if s.metrics != nil {
		metrics, profile, err := s.metrics.ApplicationMetrics(ctx, req)
		snapshot.Profile = profile
		if err != nil {
			snapshot.MetricsError = err.Error()
		} else {
			snapshot.Metrics = metrics
			snapshot.MetricsAvailable = true
			snapshot.OperationalHealth = deriveOperationalHealth(metrics)
		}
	}

	if s.logs != nil {
		logs, err := s.logs.ApplicationLogs(ctx, LogScope{Namespace: app.Namespace, AppName: app.Name}, s.lookback, s.limit)
		if err != nil {
			snapshot.LogsError = err.Error()
		} else {
			snapshot.Logs = logs
			snapshot.LogsAvailable = true
		}
	}

	if s.metrics == nil && s.logs == nil {
		snapshot.MetricsError = "observability providers are not configured"
		snapshot.LogsError = "observability providers are not configured"
	}
	return snapshot
}

func (s Service) Overview(ctx context.Context, apps []domain.Application) Overview {
	if len(apps) == 0 {
		return Overview{OperationalHealth: SignalUnknown, MetricsAvailable: s.metrics != nil, LogsAvailable: s.logs != nil}
	}
	worst := SignalOK
	out := Overview{MetricsAvailable: s.metrics != nil, LogsAvailable: s.logs != nil}
	for _, app := range apps {
		snapshot := s.ApplicationSnapshot(ctx, app)
		if snapshot.Profile != "" {
			out.Profile = snapshot.Profile
		}
		if snapshot.MetricsError != "" && out.MetricsError == "" {
			out.MetricsError = snapshot.MetricsError
		}
		if snapshot.LogsError != "" && out.LogsError == "" {
			out.LogsError = snapshot.LogsError
		}
		worst = worseSignal(worst, snapshot.OperationalHealth)
	}
	out.OperationalHealth = worst
	return out
}

func deriveOperationalHealth(metrics []MetricValue) HealthSignal {
	if len(metrics) == 0 {
		return SignalUnknown
	}
	available := false
	for _, metric := range metrics {
		if !metric.Available {
			continue
		}
		available = true
		switch metric.Capability {
		case CapabilityErrorRate:
			if metric.Value >= 0.05 {
				return SignalCritical
			}
		case CapabilityLatencyP95:
			if metric.Value >= 1.5 {
				return SignalCritical
			}
		case CapabilityCPU:
			if metric.Value >= 2 {
				return SignalWarning
			}
		case CapabilityMemory:
			if metric.Value >= 1024*1024*1024 {
				return SignalWarning
			}
		}
	}
	if !available {
		return SignalUnknown
	}
	for _, metric := range metrics {
		if !metric.Available {
			continue
		}
		switch metric.Capability {
		case CapabilityErrorRate:
			if metric.Value >= 0.01 {
				return SignalWarning
			}
		case CapabilityLatencyP95:
			if metric.Value >= 0.5 {
				return SignalWarning
			}
		}
	}
	return SignalOK
}

func worseSignal(a, b HealthSignal) HealthSignal {
	severity := map[HealthSignal]int{SignalOK: 0, SignalUnknown: 1, SignalUnavailable: 1, SignalWarning: 2, SignalCritical: 3}
	if severity[b] > severity[a] {
		return b
	}
	return a
}

func WorkloadRegex(refs []domain.WorkloadRef) string {
	parts := make([]string, 0, len(refs))
	for _, ref := range refs {
		if ref.Name != "" {
			parts = append(parts, regexpQuote(ref.Name))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "|")
}

func MetricByCapability(metrics []MetricValue, capability Capability) (MetricValue, bool) {
	for _, metric := range metrics {
		if metric.Capability == capability {
			return metric, true
		}
	}
	return MetricValue{}, false
}

func UnavailableMetrics(err error, capabilities ...Capability) []MetricValue {
	message := "unavailable"
	if err != nil {
		message = err.Error()
	}
	out := make([]MetricValue, 0, len(capabilities))
	for _, capability := range capabilities {
		out = append(out, MetricValue{Capability: capability, Label: CapabilityLabel(capability), Error: message})
	}
	return out
}

func CapabilityLabel(capability Capability) string {
	switch capability {
	case CapabilityRequestRate:
		return "Request Rate"
	case CapabilityErrorRate:
		return "Error Rate"
	case CapabilityLatencyP95:
		return "p95 Latency"
	case CapabilityCPU:
		return "CPU"
	case CapabilityMemory:
		return "Memory"
	default:
		return string(capability)
	}
}

func regexpQuote(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `.`, `\.`, `+`, `\+`, `*`, `\*`, `?`, `\?`, `(`, `\(`, `)`, `\)`, `|`, `\|`, `[`, `\[`, `]`, `\]`, `{`, `\{`, `}`, `\}`, `^`, `\^`, `$`, `\$`)
	return replacer.Replace(value)
}

func JoinErrors(label string, err error) error {
	if err == nil {
		return nil
	}
	if label == "" {
		return err
	}
	return fmt.Errorf("%s: %w", label, err)
}

func IsUnavailable(err error) bool {
	return err != nil && !errors.Is(err, context.Canceled)
}
