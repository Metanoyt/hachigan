package gitops

import (
	"context"
	"fmt"

	"github.com/hachigan/hachigan/internal/domain"
)

type SyncStatus string

const (
	SyncSynced    SyncStatus = "Synced"
	SyncOutOfSync SyncStatus = "OutOfSync"
	SyncUnknown   SyncStatus = "Unknown"
)

type HealthStatus string

const (
	HealthHealthy     HealthStatus = "Healthy"
	HealthProgressing HealthStatus = "Progressing"
	HealthDegraded    HealthStatus = "Degraded"
	HealthSuspended   HealthStatus = "Suspended"
	HealthMissing     HealthStatus = "Missing"
	HealthUnknown     HealthStatus = "Unknown"
)

type Application struct {
	Name              string
	Namespace         string
	Project           string
	Sync              SyncStatus
	Health            HealthStatus
	Repository        string
	Path              string
	TargetRevision    string
	Revision          string
	DestinationServer string
	DestinationNS     string
}

type ApplicationRef struct {
	Name              string
	Project           string
	Sync              SyncStatus
	Health            HealthStatus
	Repository        string
	Path              string
	TargetRevision    string
	Revision          string
	DestinationServer string
}

type Snapshot struct {
	Applications []ApplicationRef
	Available    bool
	Error        string
}

type Provider interface {
	Applications(ctx context.Context) ([]Application, error)
}

type Service struct {
	provider Provider
}

func NewService(provider Provider) Service {
	return Service{provider: provider}
}

func (s Service) Enabled() bool {
	return s.provider != nil
}

func (s Service) ApplicationSnapshot(ctx context.Context, app domain.Application) Snapshot {
	if s.provider == nil {
		return Snapshot{Error: "GitOps provider is not configured"}
	}
	apps, err := s.provider.Applications(ctx)
	if err != nil {
		return Snapshot{Error: err.Error()}
	}
	refs := matchApplications(apps, app)
	return Snapshot{Applications: refs, Available: true}
}

func matchApplications(apps []Application, app domain.Application) []ApplicationRef {
	refs := []ApplicationRef{}
	for _, candidate := range apps {
		// Require an explicit destination namespace so an incomplete ArgoCD
		// record cannot be attached to the wrong Kubernetes application.
		if candidate.DestinationNS == "" || candidate.DestinationNS != app.Namespace {
			continue
		}
		if candidate.Name != app.Name && candidate.Name != fmt.Sprintf("%s-%s", app.Namespace, app.Name) {
			continue
		}
		refs = append(refs, ApplicationRef{
			Name:              candidate.Name,
			Project:           candidate.Project,
			Sync:              candidate.Sync,
			Health:            candidate.Health,
			Repository:        candidate.Repository,
			Path:              candidate.Path,
			TargetRevision:    candidate.TargetRevision,
			Revision:          candidate.Revision,
			DestinationServer: candidate.DestinationServer,
		})
	}
	return refs
}
