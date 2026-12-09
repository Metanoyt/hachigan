package domain

import "time"

type HealthStatus string

const (
	HealthOK       HealthStatus = "ok"
	HealthWarning  HealthStatus = "warning"
	HealthCritical HealthStatus = "critical"
	HealthUnknown  HealthStatus = "unknown"
)

type ClusterSummary struct {
	ContextName    string
	NamespaceCount int
	WorkloadCount  int
	ServiceCount   int
}

type WorkloadRef struct {
	Name      string
	Namespace string
	Kind      string
}

type ServiceRef struct {
	Name      string
	Namespace string
}

// ServiceIdentity is the normalized selector shared by telemetry providers.
type ServiceIdentity struct {
	Namespace string
	App       string
	Services  []ServiceRef
	Workloads []WorkloadRef
}

// TimeRange carries one bounded interval across metrics, logs, traces, and links.
type TimeRange struct {
	From time.Time
	To   time.Time
}

func RecentRange(now time.Time, lookback time.Duration) TimeRange {
	if lookback <= 0 {
		lookback = time.Hour
	}
	to := now.UTC()
	return TimeRange{From: to.Add(-lookback), To: to}
}

type Application struct {
	Name      string
	Namespace string
	Health    HealthStatus
	Workloads []WorkloadRef
	Services  []ServiceRef
}

func (a Application) Identity() ServiceIdentity {
	return ServiceIdentity{Namespace: a.Namespace, App: a.Name, Services: append([]ServiceRef(nil), a.Services...), Workloads: append([]WorkloadRef(nil), a.Workloads...)}
}

type Workload struct {
	Name      string
	Namespace string
	Kind      string
	Desired   int
	Ready     int
	Restarts  int
	Health    HealthStatus
}

type Service struct {
	Name      string
	Namespace string
	Type      string
	ClusterIP string
	Ports     []string
}

func DeriveHealth(desired, ready int) HealthStatus {
	if desired > 0 && ready == desired {
		return HealthOK
	}
	if desired > 0 && ready > 0 && ready < desired {
		return HealthWarning
	}
	if desired > 0 && ready == 0 {
		return HealthCritical
	}
	return HealthUnknown
}

func AggregateHealth(statuses ...HealthStatus) HealthStatus {
	if len(statuses) == 0 {
		return HealthUnknown
	}
	hasWarning := false
	hasUnknown := false
	hasOK := false
	for _, status := range statuses {
		switch status {
		case HealthCritical:
			return HealthCritical
		case HealthWarning:
			hasWarning = true
		case HealthOK:
			hasOK = true
		case HealthUnknown:
			hasUnknown = true
		}
	}
	if hasWarning {
		return HealthWarning
	}
	if hasUnknown && !hasOK {
		return HealthUnknown
	}
	return HealthOK
}
