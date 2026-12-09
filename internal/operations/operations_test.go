package operations

import (
	"context"
	"testing"

	"github.com/hachigan/hachigan/internal/domain"
)

type fakeProvider struct {
	review       AccessReview
	restartCalls int
	scaleCalls   int
}

func (f *fakeProvider) CanI(context.Context, string, string, string, string, string) (AccessReview, error) {
	return f.review, nil
}

func (*fakeProvider) RolloutStatus(context.Context, Target) (RolloutStatus, error) {
	return RolloutStatus{Complete: true}, nil
}

func (f *fakeProvider) RolloutRestart(context.Context, Target) error {
	f.restartCalls++
	return nil
}

func (f *fakeProvider) Scale(context.Context, Target, int) error {
	f.scaleCalls++
	return nil
}

func TestRolloutRestartHonorsDeniedPreflight(t *testing.T) {
	provider := &fakeProvider{review: AccessReview{Allowed: false, Reason: "no patch"}}
	result, err := NewService(provider).RolloutRestart(context.Background(), domain.WorkloadRef{Namespace: "demo", Name: "api", Kind: "Deployment"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Allowed || result.Message != "no patch" {
		t.Fatalf("result=%#v", result)
	}
	if provider.restartCalls != 0 {
		t.Fatalf("restartCalls=%d", provider.restartCalls)
	}
}

func TestRolloutRestartRunsWhenAllowed(t *testing.T) {
	provider := &fakeProvider{review: AccessReview{Allowed: true}}
	result, err := NewService(provider).RolloutRestart(context.Background(), domain.WorkloadRef{Namespace: "demo", Name: "api", Kind: "Deployment"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Allowed || provider.restartCalls != 1 {
		t.Fatalf("result=%#v restartCalls=%d", result, provider.restartCalls)
	}
}

func TestScaleRejectsUnsupportedKindsAndNegativeReplicas(t *testing.T) {
	service := NewService(&fakeProvider{review: AccessReview{Allowed: true}})
	if _, err := service.Scale(context.Background(), domain.WorkloadRef{Namespace: "demo", Name: "agent", Kind: "DaemonSet"}, 1); err == nil {
		t.Fatal("expected daemonset scale error")
	}
	if _, err := service.Scale(context.Background(), domain.WorkloadRef{Namespace: "demo", Name: "api", Kind: "Deployment"}, -1); err == nil {
		t.Fatal("expected negative replica error")
	}
}
