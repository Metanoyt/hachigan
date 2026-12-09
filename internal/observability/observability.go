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
	TraceID   string
	Message   string
}

type TraceEntry struct {
	TraceID   string
	Service   string
	Operation string
	Start     time.Time
	Duration  time.Duration
}

type MeshSignal struct {
	Name      string
	Value     float64
	Unit      string
	Available bool
	Error     string
}

type MeshSnapshot struct {
	Signals []MeshSignal
	Error   string
}

type LogScope struct {
	Identity domain.ServiceIdentity
	Workload string
}

type ApplicationRequest struct {
	Identity domain.ServiceIdentity
	Range    domain.TimeRange
	Lookback time.Duration
	Limit    int
}

type Snapshot struct {
	InfrastructureHealth domain.HealthStatus
	OperationalHealth    HealthSignal
	Range                domain.TimeRange
	Metrics              []MetricValue
	Logs                 []LogEntry
	Traces               []TraceEntry
	Mesh                 MeshSnapshot
	Profile              string
	MetricsAvailable     bool
	LogsAvailable        bool
	TracesAvailable      bool
	MetricsError         string
	LogsError            string
	TracesError          string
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

type TracesProvider interface {
	ApplicationTraces(ctx context.Context, identity domain.ServiceIdentity, interval domain.TimeRange, limit int) ([]TraceEntry, error)
}

type MeshProvider interface {
	ApplicationMesh(ctx context.Context, identity domain.ServiceIdentity, interval domain.TimeRange) MeshSnapshot
}

type Service struct {
	metrics  MetricsProvider
	logs     LogsProvider
	traces   TracesProvider
	mesh     MeshProvider
	lookback time.Duration
	limit    int
	policy   HealthPolicy
}

type HealthPolicy struct {
	ErrorRateWarning  float64
	ErrorRateCritical float64
	LatencyWarning    float64
	LatencyCritical   float64
	CPUWarning        float64
	MemoryWarning     float64
}

func NewService(metrics MetricsProvider, logs LogsProvider, lookback time.Duration, providers ...any) Service {
	if lookback <= 0 {
		lookback = 15 * time.Minute
	}
	s := Service{metrics: metrics, logs: logs, lookback: lookback, limit: 20, policy: DefaultHealthPolicy()}
	for _, provider := range providers {
		if traces, ok := provider.(TracesProvider); ok {
			s.traces = traces
		}
		if mesh, ok := provider.(MeshProvider); ok {
			s.mesh = mesh
		}
	}
	return s
}

func DefaultHealthPolicy() HealthPolicy {
	return HealthPolicy{
		ErrorRateWarning:  0.01,
		ErrorRateCritical: 0.05,
		LatencyWarning:    0.5,
		LatencyCritical:   1.5,
		CPUWarning:        2,
		MemoryWarning:     1024 * 1024 * 1024,
	}
}

func (s Service) Enabled() bool {
	return s.metrics != nil || s.logs != nil
}

func (s Service) ApplicationSnapshot(ctx context.Context, app domain.Application) Snapshot {
	identity := app.Identity()
	req := ApplicationRequest{Identity: identity, Range: domain.RecentRange(time.Now(), s.lookback), Lookback: s.lookback, Limit: s.limit}
	snapshot := Snapshot{InfrastructureHealth: app.Health, OperationalHealth: SignalUnavailable, Range: req.Range, Lookback: s.lookback, Mesh: MeshSnapshot{Error: "Istio mesh metrics are not configured"}}

	if s.metrics != nil {
		metrics, profile, err := s.metrics.ApplicationMetrics(ctx, req)
		snapshot.Profile = profile
		if err != nil {
			snapshot.MetricsError = err.Error()
		} else {
			snapshot.Metrics = metrics
			snapshot.MetricsAvailable = true
			snapshot.OperationalHealth = s.policy.Derive(metrics)
		}
	}

	if s.logs != nil {
		logs, err := s.logs.ApplicationLogs(ctx, LogScope{Identity: identity}, s.lookback, s.limit)
		if err != nil {
			snapshot.LogsError = err.Error()
		} else {
			snapshot.Logs = logs
			snapshot.LogsAvailable = true
		}
	}
	if s.traces != nil {
		traces, err := s.traces.ApplicationTraces(ctx, identity, req.Range, s.limit)
		if err != nil {
			snapshot.TracesError = err.Error()
		} else {
			snapshot.Traces = traces
			snapshot.TracesAvailable = true
		}
	}
	if s.mesh != nil {
		snapshot.Mesh = s.mesh.ApplicationMesh(ctx, identity, req.Range)
	}

	if s.metrics == nil && s.logs == nil && s.traces == nil && s.mesh == nil {
		snapshot.MetricsError = "observability providers are not configured"
		snapshot.LogsError = "observability providers are not configured"
		snapshot.TracesError = "trace provider is not configured"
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

func (p HealthPolicy) Derive(metrics []MetricValue) HealthSignal {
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
			if metric.Value >= p.ErrorRateCritical {
				return SignalCritical
			}
		case CapabilityLatencyP95:
			if metric.Value >= p.LatencyCritical {
				return SignalCritical
			}
		case CapabilityCPU:
			if metric.Value >= p.CPUWarning {
				return SignalWarning
			}
		case CapabilityMemory:
			if metric.Value >= p.MemoryWarning {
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
			if metric.Value >= p.ErrorRateWarning {
				return SignalWarning
			}
		case CapabilityLatencyP95:
			if metric.Value >= p.LatencyWarning {
				return SignalWarning
			}
		}
	}
	return SignalOK
}

func deriveOperationalHealth(metrics []MetricValue) HealthSignal {
	return DefaultHealthPolicy().Derive(metrics)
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
