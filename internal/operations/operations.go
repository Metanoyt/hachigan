package operations

import (
	"context"
	"fmt"
	"strings"

	"github.com/hachigan/hachigan/internal/domain"
)

type Target struct {
	Namespace string
	Name      string
	Kind      string
}

type AccessReview struct {
	Allowed bool
	Reason  string
}

type RolloutStatus struct {
	Target             Target
	Desired            int
	Updated            int
	Ready              int
	Generation         int64
	ObservedGeneration int64
	Complete           bool
	Message            string
}

type Result struct {
	Action  string
	Target  Target
	Allowed bool
	Message string
}

type Provider interface {
	CanI(ctx context.Context, verb, group, resource, namespace, name string) (AccessReview, error)
	RolloutStatus(ctx context.Context, target Target) (RolloutStatus, error)
	RolloutRestart(ctx context.Context, target Target) error
	Scale(ctx context.Context, target Target, replicas int) error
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

func (s Service) RolloutStatus(ctx context.Context, ref domain.WorkloadRef) (RolloutStatus, error) {
	if s.provider == nil {
		return RolloutStatus{}, fmt.Errorf("operations provider is not configured")
	}
	return s.provider.RolloutStatus(ctx, targetFromRef(ref))
}

func (s Service) RolloutRestart(ctx context.Context, ref domain.WorkloadRef) (Result, error) {
	target := targetFromRef(ref)
	if s.provider == nil {
		return Result{}, fmt.Errorf("operations provider is not configured")
	}
	resource, err := workloadResource(target.Kind)
	if err != nil {
		return Result{}, err
	}
	review, err := s.provider.CanI(ctx, "patch", "apps", resource, target.Namespace, target.Name)
	if err != nil {
		return Result{}, fmt.Errorf("preflight rollout restart: %w", err)
	}
	if !review.Allowed {
		return Result{Action: "rollout restart", Target: target, Allowed: false, Message: review.Reason}, nil
	}
	if err := s.provider.RolloutRestart(ctx, target); err != nil {
		return Result{}, err
	}
	return Result{Action: "rollout restart", Target: target, Allowed: true, Message: "restart requested"}, nil
}

func (s Service) Scale(ctx context.Context, ref domain.WorkloadRef, replicas int) (Result, error) {
	target := targetFromRef(ref)
	if replicas < 0 {
		return Result{}, fmt.Errorf("replicas must be zero or greater")
	}
	if s.provider == nil {
		return Result{}, fmt.Errorf("operations provider is not configured")
	}
	resource, err := scalableResource(target.Kind)
	if err != nil {
		return Result{}, err
	}
	review, err := s.provider.CanI(ctx, "update", "apps", resource+"/scale", target.Namespace, target.Name)
	if err != nil {
		return Result{}, fmt.Errorf("preflight scale: %w", err)
	}
	if !review.Allowed {
		return Result{Action: "scale", Target: target, Allowed: false, Message: review.Reason}, nil
	}
	if err := s.provider.Scale(ctx, target, replicas); err != nil {
		return Result{}, err
	}
	return Result{Action: "scale", Target: target, Allowed: true, Message: fmt.Sprintf("scaled to %d replicas", replicas)}, nil
}

func targetFromRef(ref domain.WorkloadRef) Target {
	return Target{Namespace: ref.Namespace, Name: ref.Name, Kind: ref.Kind}
}

func workloadResource(kind string) (string, error) {
	switch strings.ToLower(kind) {
	case "deployment", "deployments":
		return "deployments", nil
	case "statefulset", "statefulsets":
		return "statefulsets", nil
	case "daemonset", "daemonsets":
		return "daemonsets", nil
	default:
		return "", fmt.Errorf("unsupported workload kind %q", kind)
	}
}

func scalableResource(kind string) (string, error) {
	switch strings.ToLower(kind) {
	case "deployment", "deployments":
		return "deployments", nil
	case "statefulset", "statefulsets":
		return "statefulsets", nil
	default:
		return "", fmt.Errorf("%s does not support replica scaling", kind)
	}
}
