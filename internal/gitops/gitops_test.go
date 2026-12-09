package gitops

import (
	"context"
	"errors"
	"testing"

	"github.com/hachigan/hachigan/internal/domain"
)

type providerStub struct {
	apps []Application
	err  error
}

func (p providerStub) Applications(context.Context) ([]Application, error) {
	return p.apps, p.err
}

func TestApplicationSnapshotMatchesByNamespaceAndName(t *testing.T) {
	service := NewService(providerStub{apps: []Application{
		{Name: "api", Project: "default", DestinationNS: "demo", Sync: SyncSynced, Health: HealthHealthy},
		{Name: "api", DestinationNS: "prod", Sync: SyncOutOfSync},
		{Name: "api", DestinationNS: "", Sync: SyncOutOfSync},
		{Name: "demo-worker", DestinationNS: "demo", Sync: SyncSynced},
	}})

	got := service.ApplicationSnapshot(context.Background(), domain.Application{Name: "api", Namespace: "demo"})
	if !got.Available || len(got.Applications) != 1 {
		t.Fatalf("snapshot=%#v", got)
	}
	if got.Applications[0].Name != "api" || got.Applications[0].Project != "default" || got.Applications[0].Health != HealthHealthy {
		t.Fatalf("ref=%#v", got.Applications[0])
	}
}

func TestApplicationSnapshotReportsProviderErrors(t *testing.T) {
	service := NewService(providerStub{err: errors.New("boom")})
	got := service.ApplicationSnapshot(context.Background(), domain.Application{Name: "api", Namespace: "demo"})
	if got.Available || got.Error != "boom" {
		t.Fatalf("snapshot=%#v", got)
	}
}
