package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/go-logr/logr"
	"k8s.io/klog/v2"

	"github.com/hachigan/hachigan/internal/app"
	"github.com/hachigan/hachigan/internal/config"
	"github.com/hachigan/hachigan/internal/lifecycle"
	"github.com/hachigan/hachigan/internal/profiles"
	"github.com/hachigan/hachigan/internal/providers/grafana"
	"github.com/hachigan/hachigan/internal/providers/kubernetes"
	"github.com/hachigan/hachigan/internal/setupstatus"
)

// main is the entry point of the Hachigan CLI application.
// It parses command-line flags, loads the configuration, initializes
// the TUI model, and runs the Bubble Tea program.
func main() {
	klog.SetLogger(logr.Discard())
	klog.SetOutput(io.Discard)

	configPath := flag.String("config", "", "path to Hachigan YAML config")
	kubeconfig := flag.String("kubeconfig", "", "path to kubeconfig")
	status := flag.Bool("status", false, "show read-only cluster and observability setup status")
	planName := flag.String("plan", "", "show a read-only profile plan (currently: local-dev)")
	installProfile := flag.String("install", "", "review and confirm install of a profile (currently: local-dev)")
	upgradeProfile := flag.String("upgrade", "", "review Helm rendered changes and upgrade an owned profile")
	removeProfile := flag.String("remove", "", "review and confirm removal of a Hachigan-managed profile")
	withGrafana := flag.Bool("with-grafana", false, "include optional Grafana in the local-dev plan")
	withTempo := flag.Bool("with-tempo", false, "include optional Tempo tracing in the local-dev plan")
	profileOverride := flag.String("profile-override", "", "path to a version-matched local-dev customization YAML")
	enableLogsFor := flag.String("enable-logs-for", "", "enroll a namespace in local-dev log collection")
	disableLogsFor := flag.String("disable-logs-for", "", "remove a namespace from local-dev log collection")
	logsScopeStatus := flag.Bool("logs-scope-status", false, "list namespace log collection enrollment")
	enableMeshFor := flag.String("enable-mesh-for", "", "enroll a namespace in Istio sidecar injection")
	disableMeshFor := flag.String("disable-mesh-for", "", "remove a namespace from Istio sidecar injection")
	meshScopeStatus := flag.Bool("mesh-scope-status", false, "list namespace Istio sidecar enrollment")
	meshInventory := flag.Bool("mesh-inventory", false, "list discovered Istio traffic and security resources")
	provisionDashboards := flag.Bool("provision-dashboards", false, "create or update only Hachigan-owned dashboards in configured Grafana")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}
	if *kubeconfig != "" {
		cfg.Kubeconfig = *kubeconfig
	}
	modeCount := 0
	for _, enabled := range []bool{*status, *planName != "", *installProfile != "", *upgradeProfile != "", *removeProfile != "", *enableLogsFor != "", *disableLogsFor != "", *logsScopeStatus, *enableMeshFor != "", *disableMeshFor != "", *meshScopeStatus, *meshInventory, *provisionDashboards} {
		if enabled {
			modeCount++
		}
	}
	if modeCount > 1 {
		fmt.Fprintln(os.Stderr, "choose one setup, profile, or log-scope command")
		os.Exit(2)
	}
	if (*withGrafana || *withTempo || *profileOverride != "") && *planName == "" && *installProfile == "" && *upgradeProfile == "" {
		fmt.Fprintln(os.Stderr, "--with-grafana, --with-tempo, and --profile-override require --plan, --install, or --upgrade local-dev")
		os.Exit(2)
	}
	if *status {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		kube, kubeErr := kubernetes.New(cfg)
		var inventory setupstatus.SnapshotProvider
		contextName := ""
		if kubeErr != nil {
			fmt.Fprintf(os.Stderr, "Kubernetes client unavailable: %v\n", kubeErr)
		} else {
			inventory = kube
			contextName = kube.ContextName()
		}
		setupstatus.Collect(ctx, inventory, cfg, contextName).WriteTo(os.Stdout)
		return
	}
	if *provisionDashboards {
		token := os.Getenv("HACHIGAN_GRAFANA_TOKEN")
		if !cfg.GrafanaConfigured || !cfg.PrometheusConfigured || !cfg.LokiConfigured || token == "" {
			fmt.Fprintln(os.Stderr, "--provision-dashboards requires explicit Grafana, Prometheus, and Loki endpoints in config and HACHIGAN_GRAFANA_TOKEN in the environment")
			os.Exit(2)
		}
		assets, err := profiles.DashboardAssets()
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to load dashboard assets: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stdout, "Grafana dashboard provisioning review:")
		fmt.Fprintln(os.Stdout, "  - Create or update Hachigan Prometheus and Loki datasource UIDs from the configured read endpoints")
		fmt.Fprintf(os.Stdout, "  - Create or update dashboard UID %s\n", grafana.ClusterDashboardUID)
		fmt.Fprintf(os.Stdout, "  - Create or update dashboard UID %s\n", grafana.ServiceDashboardUID)
		fmt.Fprintln(os.Stdout, "  - No other dashboard UIDs are addressed; Grafana credentials are read from HACHIGAN_GRAFANA_TOKEN and are not printed.")
		if cfg.TempoConfigured {
			fmt.Fprintln(os.Stdout, "  - Create or update Hachigan Tempo datasource UID hachigan-tempo")
		}
		fmt.Fprint(os.Stdout, "Proceed? Type y to continue: ")
		answer, readErr := bufio.NewReader(os.Stdin).ReadString('\n')
		if readErr != nil && strings.TrimSpace(answer) == "" {
			fmt.Fprintf(os.Stderr, "confirmation input failed: %v\n", readErr)
			os.Exit(1)
		}
		if !strings.EqualFold(strings.TrimSpace(answer), "y") {
			fmt.Fprintln(os.Stdout, "Cancelled; no changes applied.")
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		datasources, err := grafana.ProvisionDataSources(ctx, nil, cfg.Observability.GrafanaEndpoint, token, cfg.Observability.PrometheusEndpoint, cfg.Observability.LokiEndpoint)
		for _, result := range datasources {
			fmt.Fprintf(os.Stdout, "datasource %s: %s\n", result.UID, result.Status)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "datasource provisioning failed: %v\n", err)
			os.Exit(1)
		}
		if cfg.TempoConfigured {
			result, sourceErr := grafana.ProvisionTempoDataSource(ctx, nil, cfg.Observability.GrafanaEndpoint, token, cfg.Observability.TempoEndpoint)
			if sourceErr != nil {
				fmt.Fprintf(os.Stderr, "Tempo datasource provisioning failed: %v\n", sourceErr)
				os.Exit(1)
			}
			fmt.Fprintf(os.Stdout, "datasource %s: %s\n", result.UID, result.Status)
		}
		results, err := grafana.ProvisionDashboards(ctx, nil, cfg.Observability.GrafanaEndpoint, token, assets)
		for _, result := range results {
			fmt.Fprintf(os.Stdout, "%s: %s\n", result.UID, result.Status)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "dashboard provisioning failed: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if *enableLogsFor != "" || *disableLogsFor != "" || *logsScopeStatus {
		kube, err := kubernetes.New(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Kubernetes client unavailable: %v\n", err)
			os.Exit(1)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if *logsScopeStatus {
			scopes, err := kube.NamespaceLogScopes(ctx)
			if err != nil {
				fmt.Fprintf(os.Stderr, "failed to read namespace log enrollment: %v\n", err)
				os.Exit(1)
			}
			fmt.Fprintln(os.Stdout, "Namespace log collection enrollment (hachigan.dev/logs-enabled=true):")
			for _, scope := range scopes {
				state := "disabled"
				if scope.Enabled {
					state = "enabled"
				}
				fmt.Fprintf(os.Stdout, "  %s: %s\n", scope.Name, state)
			}
			return
		}
		namespace := *enableLogsFor
		enabled := true
		if *disableLogsFor != "" {
			namespace, enabled = *disableLogsFor, false
		}
		if strings.TrimSpace(namespace) != namespace || namespace == "" {
			fmt.Fprintln(os.Stderr, "namespace must be a non-empty exact name")
			os.Exit(2)
		}
		plan, err := profiles.LocalDevPlan(kube.ContextName(), false)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to load local-dev profile: %v\n", err)
			os.Exit(1)
		}
		var alloy *profiles.Component
		for i := range plan.Components {
			if plan.Components[i].Name == "Alloy" {
				alloy = &plan.Components[i]
				break
			}
		}
		if alloy == nil {
			fmt.Fprintln(os.Stderr, "local-dev profile has no Alloy component")
			os.Exit(1)
		}
		if err := lifecycle.New(nil, kube, cfg.Kubeconfig).CheckManagedRelease(ctx, plan.Profile, *alloy); err != nil {
			fmt.Fprintf(os.Stderr, "log scope preflight failed: %v\n", err)
			os.Exit(1)
		}
		value := "true"
		verb := "Enable"
		if !enabled {
			value, verb = "removed", "Disable"
		}
		fmt.Fprintf(os.Stdout, "Namespace: %s\nLabel change: %s=%s\nWorkload restarts: none\nCollection: logs only; application metrics still require an exposed and scraped endpoint.\n", namespace, "hachigan.dev/logs-enabled", value)
		fmt.Fprintf(os.Stdout, "%s log collection for %s in context %s? Type y to continue: ", verb, namespace, kube.ContextName())
		answer, readErr := bufio.NewReader(os.Stdin).ReadString('\n')
		if readErr != nil && strings.TrimSpace(answer) == "" {
			fmt.Fprintf(os.Stderr, "confirmation input failed: %v\n", readErr)
			os.Exit(1)
		}
		if !strings.EqualFold(strings.TrimSpace(answer), "y") {
			fmt.Fprintln(os.Stdout, "Cancelled; no changes applied.")
			return
		}
		result, err := kube.SetNamespaceLogs(ctx, namespace, enabled)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to update namespace log enrollment: %v\n", err)
			os.Exit(1)
		}
		state := "disabled"
		if result.Enabled {
			state = "enabled"
		}
		fmt.Fprintf(os.Stdout, "Log collection %s for namespace %s. No workloads were restarted.\n", state, result.Name)
		return
	}
	if *enableMeshFor != "" || *disableMeshFor != "" || *meshScopeStatus || *meshInventory {
		kube, err := kubernetes.New(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Kubernetes client unavailable: %v\n", err)
			os.Exit(1)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if *meshInventory {
			resources, err := kube.IstioConfigInventory(ctx)
			if len(resources) == 0 && err == nil {
				fmt.Fprintln(os.Stdout, "No Istio traffic or security resource objects found.")
				return
			}
			fmt.Fprintln(os.Stdout, "Istio traffic and security resource inventory:")
			for _, resource := range resources {
				scope := resource.Namespace
				if scope != "" {
					scope += "/"
				}
				fmt.Fprintf(os.Stdout, "  %s %s%s\n", resource.Kind, scope, resource.Name)
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "inventory is partial: %v\n", err)
			}
			return
		}
		if *meshScopeStatus {
			scopes, err := kube.NamespaceMeshScopes(ctx)
			if err != nil {
				fmt.Fprintf(os.Stderr, "failed to read namespace mesh enrollment: %v\n", err)
				os.Exit(1)
			}
			fmt.Fprintln(os.Stdout, "Istio sidecar injection enrollment (istio-injection=enabled):")
			for _, scope := range scopes {
				state := "disabled"
				if scope.Enabled {
					state = "enabled for newly created pods"
				}
				fmt.Fprintf(os.Stdout, "  %s: %s\n", scope.Name, state)
			}
			return
		}
		namespace, enabled := *enableMeshFor, true
		if *disableMeshFor != "" {
			namespace, enabled = *disableMeshFor, false
		}
		if strings.TrimSpace(namespace) != namespace || namespace == "" {
			fmt.Fprintln(os.Stderr, "namespace must be a non-empty exact name")
			os.Exit(2)
		}
		plan, err := profiles.IstioPlan(kube.ContextName())
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to load Istio profile: %v\n", err)
			os.Exit(1)
		}
		if err := lifecycle.New(nil, kube, cfg.Kubeconfig).CheckManagedRelease(ctx, plan.Profile, plan.Components[1]); err != nil {
			fmt.Fprintf(os.Stderr, "Istio scope preflight failed: %v\n", err)
			os.Exit(1)
		}
		value, verb := "enabled", "Enable"
		if !enabled {
			value, verb = "removed", "Disable"
		}
		fmt.Fprintf(os.Stdout, "Namespace: %s\nLabel change: istio-injection=%s\nWorkload impact: existing pods are unchanged; restart workloads after enabling to inject sidecars. Restart again after disabling to remove sidecars.\nMesh signals: Istio proxy request telemetry only; application metrics and traces remain separate.\n", namespace, value)
		fmt.Fprintf(os.Stdout, "%s Istio sidecar injection for %s in context %s? Type y to continue: ", verb, namespace, kube.ContextName())
		answer, readErr := bufio.NewReader(os.Stdin).ReadString('\n')
		if readErr != nil && strings.TrimSpace(answer) == "" {
			fmt.Fprintf(os.Stderr, "confirmation input failed: %v\n", readErr)
			os.Exit(1)
		}
		if !strings.EqualFold(strings.TrimSpace(answer), "y") {
			fmt.Fprintln(os.Stdout, "Cancelled; no changes applied.")
			return
		}
		result, err := kube.SetNamespaceMesh(ctx, namespace, enabled)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to update Istio enrollment: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stdout, "Istio sidecar injection %s for namespace %s.\n", value, result.Name)
		return
	}
	if *installProfile != "" || *removeProfile != "" || *upgradeProfile != "" {
		profileName := *installProfile
		removing, upgrading := *removeProfile != "", *upgradeProfile != ""
		if removing {
			profileName = *removeProfile
		} else if upgrading {
			profileName = *upgradeProfile
		}
		if profileName != "local-dev" && profileName != "istio-sidecar" {
			fmt.Fprintf(os.Stderr, "unsupported profile %q (available: local-dev, istio-sidecar)\n", profileName)
			os.Exit(2)
		}
		if profileName == "istio-sidecar" && (*withGrafana || *withTempo) {
			fmt.Fprintln(os.Stderr, "--with-grafana and --with-tempo apply only to local-dev")
			os.Exit(2)
		}
		if (removing || upgrading) && *withGrafana {
			fmt.Fprintln(os.Stderr, "--with-grafana is unnecessary with --remove or --upgrade; all managed optional components are included")
			os.Exit(2)
		}
		kube, kubeErr := kubernetes.New(cfg)
		contextName := ""
		if kubeErr == nil {
			contextName = kube.ContextName()
		}
		var plan profiles.Plan
		var planErr error
		if profileName == "istio-sidecar" {
			plan, planErr = profiles.IstioPlan(contextName)
		} else {
			// Upgrade reviews must render every managed optional component with
			// its generated configuration, just like removal plans enumerate all
			// optional releases. Otherwise Helm Diff can propose deleting
			// Grafana dashboards and Tempo datasource configuration.
			plan, planErr = profiles.LocalDevPlanWithOverride(contextName, removing || upgrading || *withGrafana, removing || upgrading || *withTempo, *profileOverride)
		}
		if planErr != nil {
			fmt.Fprintf(os.Stderr, "failed to build profile plan: %v\n", planErr)
			os.Exit(1)
		}
		if removing {
			plan.WriteRemovalTo(os.Stdout)
		} else if upgrading {
			fmt.Fprintf(os.Stdout, "Upgrade review: profile %s v%s\nTarget context: %s\nTarget namespace: %s\n", plan.Profile.Metadata.Name, plan.Profile.Metadata.Version, contextName, plan.Profile.Spec.Namespace)
		} else {
			plan.WriteTo(os.Stdout)
		}
		if kubeErr != nil {
			fmt.Fprintf(os.Stderr, "cannot proceed without a Kubernetes context: %v\n", kubeErr)
			os.Exit(1)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		snapshot, snapshotErr := kube.Snapshot(ctx)
		if snapshotErr != nil {
			fmt.Fprintf(os.Stderr, "preflight failed: %v\n", snapshotErr)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stdout, "Preflight OK: context %s, %d namespaces, %d services.\n", snapshot.Summary.ContextName, snapshot.Summary.NamespaceCount, snapshot.Summary.ServiceCount)
		manager := lifecycle.New(nil, kube, cfg.Kubeconfig)
		components := plan.Components
		if removing || upgrading {
			components = append(append([]profiles.Component(nil), plan.Components...), plan.Optional...)
		}
		if removing {
			if checkErr := manager.CheckRemove(ctx); checkErr != nil {
				fmt.Fprintf(os.Stderr, "preflight failed: %v\n", checkErr)
				os.Exit(1)
			}
			components, checkErr := manager.ManagedComponents(ctx, plan.Profile, components)
			if checkErr != nil {
				fmt.Fprintf(os.Stderr, "preflight failed: %v\n", checkErr)
				os.Exit(1)
			}
			plan.Components, plan.Optional = components, nil
			plan.WriteRemovalTo(os.Stdout)
		} else if upgrading {
			components, checkErr := manager.ManagedComponents(ctx, plan.Profile, components)
			if checkErr != nil {
				fmt.Fprintf(os.Stderr, "upgrade preflight failed: %v\n", checkErr)
				os.Exit(1)
			}
			if len(components) == 0 {
				fmt.Fprintln(os.Stderr, "upgrade requires at least one installed Hachigan-managed component")
				os.Exit(1)
			}
			for _, component := range components {
				diff, diffErr := manager.CheckUpgrade(ctx, plan.Profile, component)
				if diffErr != nil {
					fmt.Fprintf(os.Stderr, "upgrade review failed: %v\n", diffErr)
					os.Exit(1)
				}
				fmt.Fprintf(os.Stdout, "\n--- %s (%s) ---\n%s\n", component.Name, component.Release, diff)
			}
		} else if checkErr := manager.CheckInstall(ctx, plan.Profile, components); checkErr != nil {
			fmt.Fprintf(os.Stderr, "preflight failed: %v\n", checkErr)
			os.Exit(1)
		}
		action := "Install"
		if removing {
			action = "Remove Hachigan-managed"
		} else if upgrading {
			action = "Apply reviewed upgrade"
		}
		fmt.Fprintf(os.Stdout, "%s this profile in context %s? Type y to continue: ", action, contextName)
		answer, readErr := bufio.NewReader(os.Stdin).ReadString('\n')
		if readErr != nil && strings.TrimSpace(answer) == "" {
			fmt.Fprintf(os.Stderr, "confirmation input failed: %v\n", readErr)
			os.Exit(1)
		}
		if !strings.EqualFold(strings.TrimSpace(answer), "y") {
			fmt.Fprintln(os.Stdout, "Cancelled; no changes applied.")
			return
		}
		var result lifecycle.Result
		var actionErr error
		if removing {
			result, actionErr = lifecycle.New(nil, kube, cfg.Kubeconfig).Remove(ctx, plan.Profile, components)
		} else if upgrading {
			result, actionErr = manager.Upgrade(ctx, plan.Profile, components)
		} else {
			result, actionErr = lifecycle.New(nil, kube, cfg.Kubeconfig).Install(ctx, plan.Profile, components)
		}
		result.WriteTo(os.Stdout)
		if actionErr != nil {
			fmt.Fprintf(os.Stderr, "profile action failed: %v\n", actionErr)
			os.Exit(1)
		}
		return
	}
	if *planName != "" {
		if *planName != "local-dev" && *planName != "istio-sidecar" {
			fmt.Fprintf(os.Stderr, "unsupported profile %q (available: local-dev, istio-sidecar)\n", *planName)
			os.Exit(2)
		}
		if *planName == "istio-sidecar" && (*withGrafana || *withTempo) {
			fmt.Fprintln(os.Stderr, "--with-grafana and --with-tempo apply only to local-dev")
			os.Exit(2)
		}
		contextName := ""
		kube, kubeErr := kubernetes.New(cfg)
		if kubeErr != nil {
			fmt.Fprintf(os.Stderr, "Kubernetes context unavailable: %v\n", kubeErr)
		} else {
			contextName = kube.ContextName()
		}
		var plan profiles.Plan
		var err error
		if *planName == "istio-sidecar" {
			plan, err = profiles.IstioPlan(contextName)
		} else {
			plan, err = profiles.LocalDevPlanWithOverride(contextName, *withGrafana, *withTempo, *profileOverride)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to build profile plan: %v\n", err)
			os.Exit(1)
		}
		plan.WriteTo(os.Stdout)
		return
	}

	model, err := app.New(context.Background(), cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to start Hachigan: %v\n", err)
		os.Exit(1)
	}

	if _, err := tea.NewProgram(model, tea.WithAltScreen()).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "hachigan exited with error: %v\n", err)
		os.Exit(1)
	}
}
