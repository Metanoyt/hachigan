package kubernetes

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	authv1 "k8s.io/api/authorization/v1"
	autoscalingv1 "k8s.io/api/autoscaling/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/hachigan/hachigan/internal/operations"
)

func (c *Client) CanI(ctx context.Context, verb, group, resource, namespace, name string) (operations.AccessReview, error) {
	review, err := c.clientset.AuthorizationV1().SelfSubjectAccessReviews().Create(ctx, &authv1.SelfSubjectAccessReview{
		Spec: authv1.SelfSubjectAccessReviewSpec{
			ResourceAttributes: &authv1.ResourceAttributes{
				Namespace: namespace,
				Verb:      verb,
				Group:     group,
				Resource:  resource,
				Name:      name,
			},
		},
	}, metav1.CreateOptions{})
	if err != nil {
		return operations.AccessReview{}, err
	}
	return operations.AccessReview{Allowed: review.Status.Allowed, Reason: review.Status.Reason}, nil
}

func (c *Client) RolloutStatus(ctx context.Context, target operations.Target) (operations.RolloutStatus, error) {
	switch strings.ToLower(target.Kind) {
	case "deployment", "deployments":
		item, err := c.clientset.AppsV1().Deployments(target.Namespace).Get(ctx, target.Name, metav1.GetOptions{})
		if err != nil {
			return operations.RolloutStatus{}, err
		}
		desired := int(item.Status.Replicas)
		status := operations.RolloutStatus{
			Target:             target,
			Desired:            desired,
			Updated:            int(item.Status.UpdatedReplicas),
			Ready:              int(item.Status.ReadyReplicas),
			Generation:         item.Generation,
			ObservedGeneration: item.Status.ObservedGeneration,
		}
		status.Complete = item.Status.ObservedGeneration >= item.Generation && status.Updated >= desired && status.Ready >= desired
		status.Message = rolloutMessage(status)
		return status, nil
	case "statefulset", "statefulsets":
		item, err := c.clientset.AppsV1().StatefulSets(target.Namespace).Get(ctx, target.Name, metav1.GetOptions{})
		if err != nil {
			return operations.RolloutStatus{}, err
		}
		desired := int(item.Status.Replicas)
		status := operations.RolloutStatus{
			Target:             target,
			Desired:            desired,
			Updated:            int(item.Status.UpdatedReplicas),
			Ready:              int(item.Status.ReadyReplicas),
			Generation:         item.Generation,
			ObservedGeneration: item.Status.ObservedGeneration,
		}
		status.Complete = item.Status.ObservedGeneration >= item.Generation && status.Updated >= desired && status.Ready >= desired
		status.Message = rolloutMessage(status)
		return status, nil
	case "daemonset", "daemonsets":
		item, err := c.clientset.AppsV1().DaemonSets(target.Namespace).Get(ctx, target.Name, metav1.GetOptions{})
		if err != nil {
			return operations.RolloutStatus{}, err
		}
		desired := int(item.Status.DesiredNumberScheduled)
		status := operations.RolloutStatus{
			Target:             target,
			Desired:            desired,
			Updated:            int(item.Status.UpdatedNumberScheduled),
			Ready:              int(item.Status.NumberReady),
			Generation:         item.Generation,
			ObservedGeneration: item.Status.ObservedGeneration,
		}
		status.Complete = item.Status.ObservedGeneration >= item.Generation && status.Updated >= desired && status.Ready >= desired
		status.Message = rolloutMessage(status)
		return status, nil
	default:
		return operations.RolloutStatus{}, fmt.Errorf("unsupported workload kind %q", target.Kind)
	}
}

func (c *Client) RolloutRestart(ctx context.Context, target operations.Target) error {
	patch, err := restartPatch()
	if err != nil {
		return err
	}
	switch strings.ToLower(target.Kind) {
	case "deployment", "deployments":
		_, err = c.clientset.AppsV1().Deployments(target.Namespace).Patch(ctx, target.Name, types.StrategicMergePatchType, patch, metav1.PatchOptions{})
	case "statefulset", "statefulsets":
		_, err = c.clientset.AppsV1().StatefulSets(target.Namespace).Patch(ctx, target.Name, types.StrategicMergePatchType, patch, metav1.PatchOptions{})
	case "daemonset", "daemonsets":
		_, err = c.clientset.AppsV1().DaemonSets(target.Namespace).Patch(ctx, target.Name, types.StrategicMergePatchType, patch, metav1.PatchOptions{})
	default:
		return fmt.Errorf("unsupported workload kind %q", target.Kind)
	}
	return err
}

func (c *Client) Scale(ctx context.Context, target operations.Target, replicas int) error {
	replicas32 := int32(replicas)
	scale := &autoscalingv1.Scale{
		ObjectMeta: metav1.ObjectMeta{Name: target.Name, Namespace: target.Namespace},
		Spec:       autoscalingv1.ScaleSpec{Replicas: replicas32},
	}
	switch strings.ToLower(target.Kind) {
	case "deployment", "deployments":
		_, err := c.clientset.AppsV1().Deployments(target.Namespace).UpdateScale(ctx, target.Name, scale, metav1.UpdateOptions{})
		return err
	case "statefulset", "statefulsets":
		_, err := c.clientset.AppsV1().StatefulSets(target.Namespace).UpdateScale(ctx, target.Name, scale, metav1.UpdateOptions{})
		return err
	default:
		return fmt.Errorf("%s does not support replica scaling", target.Kind)
	}
}

func restartPatch() ([]byte, error) {
	return json.Marshal(map[string]any{
		"spec": map[string]any{
			"template": map[string]any{
				"metadata": map[string]any{
					"annotations": map[string]string{
						"kubectl.kubernetes.io/restartedAt": time.Now().UTC().Format(time.RFC3339),
					},
				},
			},
		},
	})
}

func rolloutMessage(status operations.RolloutStatus) string {
	if status.Complete {
		return "rollout complete"
	}
	if status.ObservedGeneration < status.Generation {
		return "waiting for controller to observe latest generation"
	}
	return fmt.Sprintf("%d/%d updated, %d/%d ready", status.Updated, status.Desired, status.Ready, status.Desired)
}

var _ operations.Provider = (*Client)(nil)
