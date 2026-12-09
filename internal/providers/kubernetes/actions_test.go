package kubernetes

import (
	"context"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	authv1 "k8s.io/api/authorization/v1"
	autoscalingv1 "k8s.io/api/autoscaling/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"

	"github.com/hachigan/hachigan/internal/operations"
)

func TestRolloutStatusForDeployment(t *testing.T) {
	client := &Client{clientset: fake.NewSimpleClientset(
		&appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "demo", Generation: 3},
			Status:     appsv1.DeploymentStatus{Replicas: 2, UpdatedReplicas: 2, ReadyReplicas: 1, ObservedGeneration: 3},
		},
	)}

	got, err := client.RolloutStatus(context.Background(), operations.Target{Namespace: "demo", Name: "api", Kind: "Deployment"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Complete || got.Desired != 2 || got.Updated != 2 || got.Ready != 1 || got.Message != "2/2 updated, 1/2 ready" {
		t.Fatalf("unexpected status: %#v", got)
	}
}

func TestRolloutRestartPatchesPodTemplate(t *testing.T) {
	clientset := fake.NewSimpleClientset(&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "demo"}})
	client := &Client{clientset: clientset}

	if err := client.RolloutRestart(context.Background(), operations.Target{Namespace: "demo", Name: "api", Kind: "Deployment"}); err != nil {
		t.Fatal(err)
	}

	actions := clientset.Actions()
	if len(actions) != 1 {
		t.Fatalf("actions=%#v", actions)
	}
	patch, ok := actions[0].(ktesting.PatchAction)
	if !ok {
		t.Fatalf("got %T, want PatchAction", actions[0])
	}
	if patch.GetResource().Resource != "deployments" || !strings.Contains(string(patch.GetPatch()), "kubectl.kubernetes.io/restartedAt") {
		t.Fatalf("unexpected patch: resource=%s patch=%s", patch.GetResource().Resource, string(patch.GetPatch()))
	}
}

func TestScaleUpdatesDeploymentReplicas(t *testing.T) {
	clientset := fake.NewSimpleClientset()
	clientset.PrependReactor("update", "deployments", func(action ktesting.Action) (bool, runtime.Object, error) {
		update := action.(ktesting.UpdateAction)
		if update.GetSubresource() != "scale" {
			t.Fatalf("subresource=%q", update.GetSubresource())
		}
		scale := update.GetObject().(*autoscalingv1.Scale)
		if scale.Spec.Replicas != 5 {
			t.Fatalf("replicas=%d", scale.Spec.Replicas)
		}
		return true, scale, nil
	})
	client := &Client{clientset: clientset}

	if err := client.Scale(context.Background(), operations.Target{Namespace: "demo", Name: "api", Kind: "Deployment"}, 5); err != nil {
		t.Fatal(err)
	}
}

func TestCanIPassesResourceAttributes(t *testing.T) {
	clientset := fake.NewSimpleClientset()
	clientset.PrependReactor("create", "selfsubjectaccessreviews", func(action ktesting.Action) (bool, runtime.Object, error) {
		create := action.(ktesting.CreateAction)
		review := create.GetObject().(*authv1.SelfSubjectAccessReview)
		attrs := review.Spec.ResourceAttributes
		if attrs == nil || attrs.Verb != "patch" || attrs.Group != "apps" || attrs.Resource != "deployments" || attrs.Namespace != "demo" || attrs.Name != "api" {
			t.Fatalf("unexpected attrs: %#v", attrs)
		}
		return true, &authv1.SelfSubjectAccessReview{Status: authv1.SubjectAccessReviewStatus{Allowed: true}}, nil
	})
	client := &Client{clientset: clientset}

	review, err := client.CanI(context.Background(), "patch", "apps", "deployments", "demo", "api")
	if err != nil {
		t.Fatal(err)
	}
	if !review.Allowed {
		t.Fatalf("review=%#v", review)
	}
}

func TestSetNamespaceLogsPreservesOtherLabelsAndCanDisable(t *testing.T) {
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "demo", Labels: map[string]string{"team": "payments", "hachigan.dev/logs-enabled": "false"}}}
	clientset := fake.NewSimpleClientset(ns)
	client := &Client{clientset: clientset}

	got, err := client.SetNamespaceLogs(context.Background(), "demo", true)
	if err != nil || !got.Enabled {
		t.Fatalf("enable result=%#v err=%v", got, err)
	}
	updated, _ := clientset.CoreV1().Namespaces().Get(context.Background(), "demo", metav1.GetOptions{})
	if updated.Labels["team"] != "payments" || updated.Labels[logsEnabledLabel] != "true" {
		t.Fatalf("enable labels = %#v", updated.Labels)
	}
	got, err = client.SetNamespaceLogs(context.Background(), "demo", false)
	if err != nil || got.Enabled {
		t.Fatalf("disable result=%#v err=%v", got, err)
	}
	updated, _ = clientset.CoreV1().Namespaces().Get(context.Background(), "demo", metav1.GetOptions{})
	if updated.Labels["team"] != "payments" {
		t.Fatalf("disable lost unrelated labels: %#v", updated.Labels)
	}
	if _, exists := updated.Labels[logsEnabledLabel]; exists {
		t.Fatalf("disable left enrollment label: %#v", updated.Labels)
	}
}
