package kubernetes

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
)

const managedLabel = "hachigan.dev/managed"
const profileAnnotation = "hachigan.dev/profile"
const logsEnabledLabel = "hachigan.dev/logs-enabled"
const istioInjectionLabel = "istio-injection"

// LogNamespace reports explicit namespace enrollment for the local log pipeline.
type LogNamespace struct {
	Name    string
	Enabled bool
}

type MeshNamespace struct {
	Name    string
	Enabled bool
}

type IstioConfigResource struct {
	Kind      string
	Namespace string
	Name      string
}

// IstioConfigInventory returns the installed traffic and security API objects
// without requiring Istio CRDs to exist in the selected cluster.
func (c *Client) IstioConfigInventory(ctx context.Context) ([]IstioConfigResource, error) {
	preferred, discoveryErr := c.clientset.Discovery().ServerPreferredResources()
	if len(preferred) == 0 && discoveryErr != nil {
		return nil, fmt.Errorf("discover Istio APIs: %w", discoveryErr)
	}
	wanted := map[string]bool{
		"virtualservices": true, "destinationrules": true, "gateways": true, "serviceentries": true,
		"peerauthentications": true, "authorizationpolicies": true, "requestauthentications": true, "telemetries": true,
	}
	out := []IstioConfigResource{}
	for _, list := range preferred {
		groupVersion, err := schema.ParseGroupVersion(list.GroupVersion)
		if err != nil || !strings.HasSuffix(groupVersion.Group, ".istio.io") {
			continue
		}
		for _, apiResource := range list.APIResources {
			if !wanted[apiResource.Name] || strings.Contains(apiResource.Name, "/") {
				continue
			}
			resource := c.dynamic.Resource(groupVersion.WithResource(apiResource.Name))
			if apiResource.Namespaced {
				objects, err := resource.Namespace(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
				if err != nil {
					return out, fmt.Errorf("list Istio %s: %w", apiResource.Kind, err)
				}
				for _, object := range objects.Items {
					out = append(out, IstioConfigResource{Kind: apiResource.Kind, Namespace: object.GetNamespace(), Name: object.GetName()})
				}
			} else {
				objects, err := resource.List(ctx, metav1.ListOptions{})
				if err != nil {
					return out, fmt.Errorf("list Istio %s: %w", apiResource.Kind, err)
				}
				for _, object := range objects.Items {
					out = append(out, IstioConfigResource{Kind: apiResource.Kind, Name: object.GetName()})
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		if out[i].Namespace != out[j].Namespace {
			return out[i].Namespace < out[j].Namespace
		}
		return out[i].Name < out[j].Name
	})
	return out, discoveryErr
}

// SetNamespaceMesh toggles sidecar injection for newly created pods only.
func (c *Client) SetNamespaceMesh(ctx context.Context, name string, enabled bool) (MeshNamespace, error) {
	if _, err := c.clientset.CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{}); err != nil {
		return MeshNamespace{}, fmt.Errorf("get namespace %s: %w", name, err)
	}
	labels := map[string]any{}
	if enabled {
		labels[istioInjectionLabel] = "enabled"
	} else {
		labels[istioInjectionLabel] = nil
	}
	patchData, err := json.Marshal(map[string]any{"metadata": map[string]any{"labels": labels}})
	if err != nil {
		return MeshNamespace{}, fmt.Errorf("encode Istio enrollment for namespace %s: %w", name, err)
	}
	if _, err := c.clientset.CoreV1().Namespaces().Patch(ctx, name, types.MergePatchType, patchData, metav1.PatchOptions{}); err != nil {
		return MeshNamespace{}, fmt.Errorf("update Istio enrollment for namespace %s: %w", name, err)
	}
	return MeshNamespace{Name: name, Enabled: enabled}, nil
}

func (c *Client) NamespaceMeshScopes(ctx context.Context) ([]MeshNamespace, error) {
	namespaces, err := c.clientset.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list namespaces: %w", err)
	}
	out := make([]MeshNamespace, 0, len(namespaces.Items))
	for _, namespace := range namespaces.Items {
		out = append(out, MeshNamespace{Name: namespace.Name, Enabled: namespace.Labels[istioInjectionLabel] == "enabled"})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// SetNamespaceLogs updates only Hachigan's log enrollment label and preserves
// every other namespace label. It never creates a namespace or restarts pods.
func (c *Client) SetNamespaceLogs(ctx context.Context, name string, enabled bool) (LogNamespace, error) {
	_, err := c.clientset.CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return LogNamespace{}, fmt.Errorf("get namespace %s: %w", name, err)
	}
	labels := map[string]any{}
	if enabled {
		labels[logsEnabledLabel] = "true"
	} else {
		labels[logsEnabledLabel] = nil
	}
	patch := map[string]any{"metadata": map[string]any{"labels": labels}}
	patchData, err := json.Marshal(patch)
	if err != nil {
		return LogNamespace{}, fmt.Errorf("encode log enrollment for namespace %s: %w", name, err)
	}
	if _, err := c.clientset.CoreV1().Namespaces().Patch(ctx, name, types.MergePatchType, patchData, metav1.PatchOptions{}); err != nil {
		return LogNamespace{}, fmt.Errorf("update log enrollment for namespace %s: %w", name, err)
	}
	return LogNamespace{Name: name, Enabled: enabled}, nil
}

// NamespaceLogScopes lists explicit log enrollment across all namespaces.
func (c *Client) NamespaceLogScopes(ctx context.Context) ([]LogNamespace, error) {
	namespaces, err := c.clientset.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list namespaces: %w", err)
	}
	out := make([]LogNamespace, 0, len(namespaces.Items))
	for _, namespace := range namespaces.Items {
		out = append(out, LogNamespace{Name: namespace.Name, Enabled: namespace.Labels[logsEnabledLabel] == "true"})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// EnsureManagedNamespace creates the dedicated profile namespace when absent.
// Existing namespaces are left untouched and are never marked as Hachigan-owned.
func (c *Client) EnsureManagedNamespace(ctx context.Context, name, profile string) (bool, error) {
	_, err := c.clientset.CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{})
	if err == nil {
		return false, nil
	}
	if !apierrors.IsNotFound(err) {
		return false, fmt.Errorf("check namespace %s: %w", name, err)
	}
	_, err = c.clientset.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:   name,
			Labels: map[string]string{managedLabel: "true"},
			Annotations: map[string]string{
				profileAnnotation: profile,
			},
		},
	}, metav1.CreateOptions{})
	if err != nil {
		return false, fmt.Errorf("create namespace %s: %w", name, err)
	}
	return true, nil
}

// DeleteManagedNamespaceIfEmpty removes only a Hachigan-created namespace after
// discovery confirms that every listable namespaced API has no remaining objects.
func (c *Client) DeleteManagedNamespaceIfEmpty(ctx context.Context, name, profile string) (bool, error) {
	ns, err := c.clientset.CoreV1().Namespaces().Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("get namespace %s: %w", name, err)
	}
	if ns.Labels[managedLabel] != "true" || ns.Annotations[profileAnnotation] != profile {
		return false, nil
	}
	resourceLists, err := c.clientset.Discovery().ServerPreferredNamespacedResources()
	if err != nil {
		return false, fmt.Errorf("discover namespaced resources before removing %s: %w", name, err)
	}
	for _, list := range resourceLists {
		groupVersion, err := schema.ParseGroupVersion(list.GroupVersion)
		if err != nil {
			return false, fmt.Errorf("parse resource group version %q: %w", list.GroupVersion, err)
		}
		for _, resource := range list.APIResources {
			if !resource.Namespaced || strings.Contains(resource.Name, "/") || !containsVerb(resource.Verbs, "list") {
				continue
			}
			items, err := c.dynamic.Resource(groupVersion.WithResource(resource.Name)).Namespace(name).List(ctx, metav1.ListOptions{Limit: 1})
			if apierrors.IsNotFound(err) {
				continue
			}
			if err != nil {
				return false, fmt.Errorf("verify namespace %s is empty (%s): %w", name, resource.Name, err)
			}
			if len(items.Items) > 0 {
				return false, nil
			}
		}
	}
	if err := c.clientset.CoreV1().Namespaces().Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
		return false, fmt.Errorf("delete managed namespace %s: %w", name, err)
	}
	return true, nil
}

func containsVerb(verbs metav1.Verbs, want string) bool {
	for _, verb := range verbs {
		if verb == want {
			return true
		}
	}
	return false
}
