package kubernetes

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/hachigan/hachigan/internal/config"
	"github.com/hachigan/hachigan/internal/domain"
)

type Client struct {
	clientset   kubernetes.Interface
	dynamic     dynamic.Interface
	contextName string
	namespaces  map[string]struct{}
}

const snapshotNamespaceConcurrency = 8

type namespaceInventory struct {
	index        int
	deployments  []appsv1.Deployment
	statefulSets []appsv1.StatefulSet
	daemonSets   []appsv1.DaemonSet
	services     []corev1.Service
	err          error
}

// ContextName returns the kubeconfig context selected when the client was created.
func (c *Client) ContextName() string {
	return c.contextName
}

// New is the Kubernetes client constructor.
// Inputs:
//   - cfg: Config struct specifying settings like Kubeconfig path and namespaces whitelist
//
// Outputs:
//   - *Client: pointer to the initialized Client
//   - error: any error during Kubernetes config parsing or clientset construction
func New(cfg config.Config) (*Client, error) {
	kubeconfig := cfg.Kubeconfig
	if kubeconfig == "" {
		if home, err := os.UserHomeDir(); err == nil {
			kubeconfig = filepath.Join(home, ".kube", "config")
		}
	}

	loadingRules := &clientcmd.ClientConfigLoadingRules{ExplicitPath: kubeconfig}
	overrides := &clientcmd.ConfigOverrides{}
	clientConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, overrides)
	restConfig, err := clientConfig.ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("build kubernetes config: %w", err)
	}
	restConfig.QPS = 50
	restConfig.Burst = 100
	rawConfig, err := clientConfig.RawConfig()
	if err != nil {
		return nil, fmt.Errorf("read kubeconfig: %w", err)
	}
	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("create kubernetes client: %w", err)
	}
	dynamicClient, err := dynamic.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("create dynamic kubernetes client: %w", err)
	}

	nsFilter := make(map[string]struct{}, len(cfg.Namespaces))
	for _, namespace := range cfg.Namespaces {
		if namespace != "" {
			nsFilter[namespace] = struct{}{}
		}
	}

	return &Client{clientset: clientset, dynamic: dynamicClient, contextName: rawConfig.CurrentContext, namespaces: nsFilter}, nil
}

// ClusterSummary retrieves the general counts of active resources in the cluster.
// Inputs:
//   - ctx: context for cancellation/timeouts
//
// Outputs:
//   - domain.ClusterSummary: summary metadata including namespace, workload, and service counts
//   - error: any error from cluster snapshotting
func (c *Client) ClusterSummary(ctx context.Context) (domain.ClusterSummary, error) {
	snapshot, err := c.Snapshot(ctx)
	if err != nil {
		return domain.ClusterSummary{}, err
	}
	return snapshot.Summary, nil
}

// Snapshot takes a point-in-time snapshot of monitored Kubernetes resources.
// Inputs:
//   - ctx: context for cancellation/timeouts
//
// Outputs:
//   - Snapshot: struct containing cluster summary, namespaces, workloads, services, and apps
//   - error: any error querying Kubernetes APIs
func (c *Client) Snapshot(ctx context.Context) (Snapshot, error) {
	namespaces, err := c.Namespaces(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	inventories, err := c.snapshotNamespaces(ctx, namespaces)
	if err != nil {
		return Snapshot{}, err
	}
	workloads, services, apps := mapSnapshotResources(inventories)
	return Snapshot{
		Summary: domain.ClusterSummary{
			ContextName:    c.contextName,
			NamespaceCount: len(namespaces),
			WorkloadCount:  len(workloads),
			ServiceCount:   len(services),
		},
		Namespaces: namespaces,
		Workloads:  workloads,
		Services:   services,
		Apps:       apps,
	}, nil
}

func (c *Client) snapshotNamespaces(ctx context.Context, namespaces []string) ([]namespaceInventory, error) {
	if len(namespaces) == 0 {
		return nil, nil
	}
	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	workers := min(snapshotNamespaceConcurrency, len(namespaces))
	jobs := make(chan int, len(namespaces))
	results := make(chan namespaceInventory, len(namespaces))
	for i := range namespaces {
		jobs <- i
	}
	close(jobs)

	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-workCtx.Done():
					return
				case index, ok := <-jobs:
					if !ok {
						return
					}
					inventory := c.inventoryForNamespace(workCtx, index, namespaces[index])
					results <- inventory
					if inventory.err != nil {
						cancel()
						return
					}
				}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	inventories := make([]namespaceInventory, len(namespaces))
	for inventory := range results {
		inventories[inventory.index] = inventory
	}
	for _, inventory := range inventories {
		if inventory.err != nil && !errors.Is(inventory.err, context.Canceled) {
			return nil, inventory.err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, inventory := range inventories {
		if inventory.err != nil {
			return nil, inventory.err
		}
	}
	return inventories, nil
}

func (c *Client) inventoryForNamespace(ctx context.Context, index int, namespace string) namespaceInventory {
	inventory := namespaceInventory{index: index}
	errs := make(chan error, 4)
	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		list, err := c.clientset.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			errs <- fmt.Errorf("list deployments in %s: %w", namespace, err)
			return
		}
		inventory.deployments = list.Items
	}()
	go func() {
		defer wg.Done()
		list, err := c.clientset.AppsV1().StatefulSets(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			errs <- fmt.Errorf("list statefulsets in %s: %w", namespace, err)
			return
		}
		inventory.statefulSets = list.Items
	}()
	go func() {
		defer wg.Done()
		list, err := c.clientset.AppsV1().DaemonSets(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			errs <- fmt.Errorf("list daemonsets in %s: %w", namespace, err)
			return
		}
		inventory.daemonSets = list.Items
	}()
	go func() {
		defer wg.Done()
		list, err := c.clientset.CoreV1().Services(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			errs <- fmt.Errorf("list services in %s: %w", namespace, err)
			return
		}
		inventory.services = list.Items
	}()
	wg.Wait()
	close(errs)
	for err := range errs {
		if inventory.err == nil {
			inventory.err = err
		}
	}
	return inventory
}

func mapSnapshotResources(inventories []namespaceInventory) ([]domain.Workload, []domain.Service, []domain.Application) {
	workloads := make([]domain.Workload, 0)
	services := make([]domain.Service, 0)
	grouped := make(map[string]*domain.Application)
	for _, inventory := range inventories {
		for _, item := range inventory.deployments {
			mapped := mapDeployment(item)
			workloads = append(workloads, mapped.workload)
			addWorkloadToApp(grouped, mapped)
		}
		for _, item := range inventory.statefulSets {
			mapped := mapStatefulSet(item)
			workloads = append(workloads, mapped.workload)
			addWorkloadToApp(grouped, mapped)
		}
		for _, item := range inventory.daemonSets {
			mapped := mapDaemonSet(item)
			workloads = append(workloads, mapped.workload)
			addWorkloadToApp(grouped, mapped)
		}
		for _, item := range inventory.services {
			mapped := mapService(item)
			services = append(services, mapped.service)
			addServiceToApp(grouped, mapped)
		}
	}

	apps := make([]domain.Application, 0, len(grouped))
	for _, app := range grouped {
		if len(app.Workloads) == 0 {
			app.Health = domain.HealthUnknown
		}
		apps = append(apps, *app)
	}
	sort.Slice(workloads, func(i, j int) bool {
		return workloads[i].Namespace+"/"+workloads[i].Name < workloads[j].Namespace+"/"+workloads[j].Name
	})
	sort.Slice(services, func(i, j int) bool {
		return services[i].Namespace+"/"+services[i].Name < services[j].Namespace+"/"+services[j].Name
	})
	sort.Slice(apps, func(i, j int) bool { return apps[i].Namespace+"/"+apps[i].Name < apps[j].Namespace+"/"+apps[j].Name })
	return workloads, services, apps
}

// Namespaces lists namespace names, filtered by the namespace configuration.
// Inputs:
//   - ctx: context for cancellation/timeouts
//
// Outputs:
//   - []string: sorted list of namespace names
//   - error: any error listing namespaces from core client API
func (c *Client) Namespaces(ctx context.Context) ([]string, error) {
	list, err := c.clientset.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list namespaces: %w", err)
	}
	names := make([]string, 0, len(list.Items))
	for _, ns := range list.Items {
		if c.includeNamespace(ns.Name) {
			names = append(names, ns.Name)
		}
	}
	sort.Strings(names)
	return names, nil
}

// Workloads retrieves workloads across all filtered namespaces.
// Inputs:
//   - ctx: context for cancellation/timeouts
//
// Outputs:
//   - []domain.Workload: list of active workloads
//   - error: any error querying namespaces or workloads
func (c *Client) Workloads(ctx context.Context) ([]domain.Workload, error) {
	namespaces, err := c.Namespaces(ctx)
	if err != nil {
		return nil, err
	}
	return c.workloadsForNamespaces(ctx, namespaces)
}

// workloadsForNamespaces retrieves Deployments, StatefulSets, and DaemonSets for specific namespaces.
// Inputs:
//   - ctx: context for cancellation/timeouts
//   - namespaces: list of namespace names to scan
//
// Outputs:
//   - []domain.Workload: combined slice of workload resources sorted by namespace and name
//   - error: any error querying respective workload endpoints
func (c *Client) workloadsForNamespaces(ctx context.Context, namespaces []string) ([]domain.Workload, error) {
	var out []domain.Workload
	for _, namespace := range namespaces {
		deployments, err := c.clientset.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, fmt.Errorf("list deployments in %s: %w", namespace, err)
		}
		for _, item := range deployments.Items {
			out = append(out, mapDeployment(item).workload)
		}

		statefulSets, err := c.clientset.AppsV1().StatefulSets(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, fmt.Errorf("list statefulsets in %s: %w", namespace, err)
		}
		for _, item := range statefulSets.Items {
			out = append(out, mapStatefulSet(item).workload)
		}

		daemonSets, err := c.clientset.AppsV1().DaemonSets(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, fmt.Errorf("list daemonsets in %s: %w", namespace, err)
		}
		for _, item := range daemonSets.Items {
			out = append(out, mapDaemonSet(item).workload)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Namespace+"/"+out[i].Name < out[j].Namespace+"/"+out[j].Name
	})
	return out, nil
}

// Services retrieves services across all filtered namespaces.
// Inputs:
//   - ctx: context for cancellation/timeouts
//
// Outputs:
//   - []domain.Service: list of services
//   - error: any error querying namespaces or services
func (c *Client) Services(ctx context.Context) ([]domain.Service, error) {
	namespaces, err := c.Namespaces(ctx)
	if err != nil {
		return nil, err
	}
	return c.servicesForNamespaces(ctx, namespaces)
}

// servicesForNamespaces queries services within the list of target namespaces.
// Inputs:
//   - ctx: context for cancellation/timeouts
//   - namespaces: slice of namespace names to query
//
// Outputs:
//   - []domain.Service: list of service models sorted by namespace and name
//   - error: any error querying service endpoints
func (c *Client) servicesForNamespaces(ctx context.Context, namespaces []string) ([]domain.Service, error) {
	var out []domain.Service
	for _, namespace := range namespaces {
		services, err := c.clientset.CoreV1().Services(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, fmt.Errorf("list services in %s: %w", namespace, err)
		}
		for _, item := range services.Items {
			out = append(out, mapService(item).service)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Namespace+"/"+out[i].Name < out[j].Namespace+"/"+out[j].Name
	})
	return out, nil
}

// Applications retrieves logical application boundaries across all filtered namespaces.
// Inputs:
//   - ctx: context for cancellation/timeouts
//
// Outputs:
//   - []domain.Application: list of logical application models
//   - error: any error querying namespaces or application assets
func (c *Client) Applications(ctx context.Context) ([]domain.Application, error) {
	namespaces, err := c.Namespaces(ctx)
	if err != nil {
		return nil, err
	}
	return c.applicationsForNamespaces(ctx, namespaces)
}

// applicationsForNamespaces groups workloads and services in target namespaces into logical applications based on labels.
// Inputs:
//   - ctx: context for cancellation/timeouts
//   - namespaces: slice of namespace names to query
//
// Outputs:
//   - []domain.Application: logical applications list sorted by namespace and name
//   - error: any error querying workloads or services
func (c *Client) applicationsForNamespaces(ctx context.Context, namespaces []string) ([]domain.Application, error) {
	grouped := map[string]*domain.Application{}
	for _, namespace := range namespaces {
		deployments, err := c.clientset.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, fmt.Errorf("list deployments in %s: %w", namespace, err)
		}
		for _, item := range deployments.Items {
			addWorkloadToApp(grouped, mapDeployment(item))
		}

		statefulSets, err := c.clientset.AppsV1().StatefulSets(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, fmt.Errorf("list statefulsets in %s: %w", namespace, err)
		}
		for _, item := range statefulSets.Items {
			addWorkloadToApp(grouped, mapStatefulSet(item))
		}

		daemonSets, err := c.clientset.AppsV1().DaemonSets(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, fmt.Errorf("list daemonsets in %s: %w", namespace, err)
		}
		for _, item := range daemonSets.Items {
			addWorkloadToApp(grouped, mapDaemonSet(item))
		}

		services, err := c.clientset.CoreV1().Services(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, fmt.Errorf("list services in %s: %w", namespace, err)
		}
		for _, item := range services.Items {
			addServiceToApp(grouped, mapService(item))
		}
	}

	apps := make([]domain.Application, 0, len(grouped))
	for _, app := range grouped {
		if len(app.Workloads) == 0 {
			app.Health = domain.HealthUnknown
		}
		apps = append(apps, *app)
	}
	sort.Slice(apps, func(i, j int) bool {
		return apps[i].Namespace+"/"+apps[i].Name < apps[j].Namespace+"/"+apps[j].Name
	})
	return apps, nil
}

// includeNamespace checks if a namespace is included in the configuration filter.
// Inputs:
//   - namespace: namespace name
//
// Outputs:
//   - bool: true if the namespace should be included
func (c *Client) includeNamespace(namespace string) bool {
	if len(c.namespaces) == 0 {
		return true
	}
	_, ok := c.namespaces[namespace]
	return ok
}

// ensureApp retrieves an application from the map, or instantiates a new one if it is missing.
// Inputs:
//   - grouped: map of grouped applications
//   - name: application name
//   - namespace: application namespace
//
// Outputs:
//   - *domain.Application: pointer to the existing or new application
func ensureApp(grouped map[string]*domain.Application, name, namespace string) *domain.Application {
	key := namespace + "/" + name
	if app, ok := grouped[key]; ok {
		return app
	}
	grouped[key] = &domain.Application{Name: name, Namespace: namespace, Health: domain.HealthUnknown}
	return grouped[key]
}

func addWorkloadToApp(grouped map[string]*domain.Application, mapped mappedWorkload) {
	workload := mapped.workload
	app := ensureApp(grouped, mapped.appName, workload.Namespace)
	app.Workloads = append(app.Workloads, domain.WorkloadRef{Name: workload.Name, Namespace: workload.Namespace, Kind: workload.Kind})
	app.Health = domain.AggregateHealth(app.Health, workload.Health)
}

func addServiceToApp(grouped map[string]*domain.Application, mapped mappedService) {
	service := mapped.service
	app := ensureApp(grouped, mapped.appName, service.Namespace)
	app.Services = append(app.Services, domain.ServiceRef{Name: service.Name, Namespace: service.Namespace})
}

// servicePorts formats service ports as standard strings.
// Inputs:
//   - ports: slice of service ports defined in a Kubernetes service
//
// Outputs:
//   - []string: slice of formatted port/protocol strings
func servicePorts(ports []corev1.ServicePort) []string {
	out := make([]string, 0, len(ports))
	for _, port := range ports {
		value := strconv.Itoa(int(port.Port))
		if port.Protocol != "" {
			value += "/" + string(port.Protocol)
		}
		out = append(out, value)
	}
	return out
}
