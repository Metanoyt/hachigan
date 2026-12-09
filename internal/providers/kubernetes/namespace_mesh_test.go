package kubernetes

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestSetNamespaceMeshPreservesLabelsAndReversesEnrollment(t *testing.T) {
	clientset := fake.NewSimpleClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "demo", Labels: map[string]string{"owner": "team-a", "istio-injection": "disabled"}}})
	client := &Client{clientset: clientset}
	result, err := client.SetNamespaceMesh(context.Background(), "demo", true)
	if err != nil || !result.Enabled {
		t.Fatalf("enable result=%#v err=%v", result, err)
	}
	ns, _ := clientset.CoreV1().Namespaces().Get(context.Background(), "demo", metav1.GetOptions{})
	if ns.Labels["owner"] != "team-a" || ns.Labels["istio-injection"] != "enabled" {
		t.Fatalf("labels after enable = %#v", ns.Labels)
	}
	if _, err := client.SetNamespaceMesh(context.Background(), "demo", false); err != nil {
		t.Fatal(err)
	}
	ns, _ = clientset.CoreV1().Namespaces().Get(context.Background(), "demo", metav1.GetOptions{})
	if ns.Labels["owner"] != "team-a" || ns.Labels["istio-injection"] != "" {
		t.Fatalf("labels after disable = %#v", ns.Labels)
	}
}
