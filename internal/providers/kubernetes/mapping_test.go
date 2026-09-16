package kubernetes

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/hachigan/hachigan/internal/domain"
)

func TestWorkloadsForNamespacesMapsSupportedKinds(t *testing.T) {
	client := &Client{clientset: fake.NewSimpleClientset(
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "demo"}, Status: appsv1.DeploymentStatus{Replicas: 2, ReadyReplicas: 2}},
		&appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "demo"}, Status: appsv1.StatefulSetStatus{Replicas: 1, ReadyReplicas: 0}},
		&appsv1.DaemonSet{ObjectMeta: metav1.ObjectMeta{Name: "agent", Namespace: "demo"}, Status: appsv1.DaemonSetStatus{DesiredNumberScheduled: 3, NumberReady: 1}},
	)}

	got, err := client.workloadsForNamespaces(context.Background(), []string{"demo"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d workloads, want 3: %#v", len(got), got)
	}
	want := map[string]domain.HealthStatus{"Deployment/api": domain.HealthOK, "StatefulSet/db": domain.HealthCritical, "DaemonSet/agent": domain.HealthWarning}
	for _, workload := range got {
		key := workload.Kind + "/" + workload.Name
		if workload.Health != want[key] {
			t.Fatalf("%s health = %s, want %s", key, workload.Health, want[key])
		}
	}
}

func TestApplicationsForNamespacesGroupsWorkloadsAndServices(t *testing.T) {
	client := &Client{clientset: fake.NewSimpleClientset(
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "demo", Labels: map[string]string{"app.kubernetes.io/name": "shop"}}, Status: appsv1.DeploymentStatus{Replicas: 2, ReadyReplicas: 2}},
		&appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "demo", Labels: map[string]string{"app": "shop"}}, Status: appsv1.StatefulSetStatus{Replicas: 1, ReadyReplicas: 1}},
		&appsv1.DaemonSet{ObjectMeta: metav1.ObjectMeta{Name: "node-agent", Namespace: "demo"}, Status: appsv1.DaemonSetStatus{DesiredNumberScheduled: 2, NumberReady: 0}},
		&corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "demo", Labels: map[string]string{"app.kubernetes.io/name": "shop"}}, Spec: corev1.ServiceSpec{Type: corev1.ServiceTypeClusterIP}},
	)}

	got, err := client.applicationsForNamespaces(context.Background(), []string{"demo"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d apps, want 2: %#v", len(got), got)
	}
	if got[0].Name != "node-agent" || got[0].Health != domain.HealthCritical {
		t.Fatalf("unexpected fallback app: %#v", got[0])
	}
	if got[1].Name != "shop" || got[1].Health != domain.HealthOK || len(got[1].Workloads) != 2 || len(got[1].Services) != 1 {
		t.Fatalf("unexpected grouped app: %#v", got[1])
	}
}
