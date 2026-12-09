package orchestrator

import (
	"github.com/hachigan/hachigan/internal/domain"
	"github.com/hachigan/hachigan/internal/gitops"
	"github.com/hachigan/hachigan/internal/observability"
	"github.com/hachigan/hachigan/internal/operations"
)

type OverviewView struct {
	Summary              domain.ClusterSummary
	ProblematicWorkloads []domain.Workload
}

type ApplicationsView struct {
	Applications []domain.Application
}

type ApplicationDetailView struct {
	Application   domain.Application
	Workloads     []domain.Workload
	Services      []domain.Service
	Observability observability.Snapshot
	Rollouts      []operations.RolloutStatus
	GitOps        gitops.Snapshot
}

type ApplicationObservability struct {
	Application domain.Application
	Snapshot    observability.Snapshot
}

type ObservabilityView struct{ Applications []ApplicationObservability }

type ClusterInventoryView struct {
	Namespaces []string
	Workloads  []domain.Workload
	Services   []domain.Service
}
