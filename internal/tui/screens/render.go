package screens

import (
	"fmt"
	"strings"

	"github.com/hachigan/hachigan/internal/domain"
	"github.com/hachigan/hachigan/internal/orchestrator"
	"github.com/hachigan/hachigan/internal/tui/components"
)

// Header renders the standard top navigation header for all TUI screens.
// Inputs:
//   - active: the name of the active screen
//
// Outputs:
//   - string: the rendered header text
func Header(active string) string {
	return components.TitleStyle.Render("Hachigan") + components.MutedStyle.Render("  [1] Overview  [2] Applications  [3] Cluster  [4] Observability  [r] Refresh  [q] Quit") + "\n" + components.MutedStyle.Render("Active: "+active) + "\n\n"
}

// Overview renders the main Overview screen layout.
// Inputs:
//   - view: current Overview data containing cluster resource counts and unhealthy workloads
//
// Outputs:
//   - string: the rendered Overview screen layout
func Overview(view orchestrator.OverviewView) string {
	var b strings.Builder
	b.WriteString(Header("Overview"))
	b.WriteString(fmt.Sprintf("Context:    %s\n", view.Summary.ContextName))
	b.WriteString(fmt.Sprintf("Namespaces: %d\n", view.Summary.NamespaceCount))
	b.WriteString(fmt.Sprintf("Workloads:  %d\n", view.Summary.WorkloadCount))
	b.WriteString(fmt.Sprintf("Services:   %d\n\n", view.Summary.ServiceCount))
	b.WriteString(components.TitleStyle.Render("Problematic workloads") + "\n")
	if len(view.ProblematicWorkloads) == 0 {
		b.WriteString(components.MutedStyle.Render("No warning or critical workloads inferred from readiness.") + "\n")
		return b.String()
	}
	for _, workload := range view.ProblematicWorkloads {
		b.WriteString(fmt.Sprintf("%s/%s %-12s %s %d/%d ready\n", workload.Namespace, workload.Name, workload.Kind, Health(workload.Health), workload.Ready, workload.Desired))
	}
	return b.String()
}

// Applications renders the applications list view with a pointer index.
// Inputs:
//   - view: applications list dataset
//   - cursor: the highlighted index pointer
//
// Outputs:
//   - string: the rendered applications directory screen layout
func Applications(view orchestrator.ApplicationsView, cursor int) string {
	var b strings.Builder
	b.WriteString(Header("Applications"))
	b.WriteString(fmt.Sprintf("%-26s %-18s %-10s %-10s %-8s\n", "Name", "Namespace", "Health", "Workloads", "Services"))
	for i, app := range view.Applications {
		line := fmt.Sprintf("%-26s %-18s %-10s %-10d %-8d", app.Name, app.Namespace, app.Health, len(app.Workloads), len(app.Services))
		if i == cursor {
			b.WriteString(components.SelectedStyle.Render(line) + "\n")
		} else {
			b.WriteString(line + "\n")
		}
	}
	if len(view.Applications) == 0 {
		b.WriteString(components.MutedStyle.Render("No applications found from P1 Kubernetes label heuristic.") + "\n")
	}
	b.WriteString("\n" + components.MutedStyle.Render("Use up/down to select, enter to inspect.") + "\n")
	return b.String()
}

// ApplicationDetail renders resource details and mappings for a chosen application.
// Inputs:
//   - view: details data of the selected application
//
// Outputs:
//   - string: the rendered detailed application screen layout
func ApplicationDetail(view orchestrator.ApplicationDetailView) string {
	var b strings.Builder
	b.WriteString(Header("Application Detail"))
	b.WriteString(fmt.Sprintf("%s/%s  health=%s\n\n", view.Application.Namespace, view.Application.Name, Health(view.Application.Health)))
	b.WriteString(components.TitleStyle.Render("Observability") + "\n")
	b.WriteString(fmt.Sprintf("Infrastructure: %s  Operational: %s\n", Health(view.Observability.InfrastructureHealth), string(view.Observability.OperationalHealth)))
	for _, metric := range view.Observability.Metrics {
		if metric.Available {
			b.WriteString(fmt.Sprintf("%-14s %8.3f %s\n", metric.Label, metric.Value, metric.Unit))
		} else {
			b.WriteString(fmt.Sprintf("%-14s unavailable\n", metric.Label))
		}
	}
	if len(view.Observability.Logs) > 0 {
		b.WriteString("Recent Logs\n")
		for _, log := range view.Observability.Logs {
			b.WriteString(fmt.Sprintf("%s %s\n", log.Timestamp.Format("15:04:05"), log.Message))
		}
	} else {
		b.WriteString("Recent Logs: unavailable or empty\n")
	}
	b.WriteString("\n")
	b.WriteString(components.TitleStyle.Render("Workloads") + "\n")
	for _, workload := range view.Workloads {
		b.WriteString(fmt.Sprintf("%-12s %-28s %s %d/%d ready restarts=%d\n", workload.Kind, workload.Name, Health(workload.Health), workload.Ready, workload.Desired, workload.Restarts))
	}
	if len(view.Workloads) == 0 {
		b.WriteString(components.MutedStyle.Render("No workloads linked to this application.") + "\n")
	}
	b.WriteString("\n" + components.TitleStyle.Render("Services") + "\n")
	for _, service := range view.Services {
		b.WriteString(fmt.Sprintf("%-28s %-12s %-16s %s\n", service.Name, service.Type, service.ClusterIP, strings.Join(service.Ports, ", ")))
	}
	if len(view.Services) == 0 {
		b.WriteString(components.MutedStyle.Render("No services linked to this application.") + "\n")
	}
	b.WriteString("\n" + components.MutedStyle.Render("Press esc/backspace to return to applications.") + "\n")
	return b.String()
}

// Cluster renders the global inventory list view of the Kubernetes cluster state.
// Inputs:
//   - view: catalog containing all active workloads, namespaces, and services
//
// Outputs:
//   - string: the rendered cluster inventory screen layout
func Cluster(view orchestrator.ClusterInventoryView) string {
	var b strings.Builder
	b.WriteString(Header("Cluster"))
	b.WriteString(components.TitleStyle.Render("Namespaces") + "\n")
	for _, namespace := range view.Namespaces {
		b.WriteString("  " + namespace + "\n")
	}
	b.WriteString("\n" + components.TitleStyle.Render("Workloads") + "\n")
	for _, workload := range view.Workloads {
		b.WriteString(fmt.Sprintf("%s/%s %-12s %s %d/%d ready\n", workload.Namespace, workload.Name, workload.Kind, Health(workload.Health), workload.Ready, workload.Desired))
	}
	b.WriteString("\n" + components.TitleStyle.Render("Services") + "\n")
	for _, service := range view.Services {
		b.WriteString(fmt.Sprintf("%s/%s %-12s %s\n", service.Namespace, service.Name, service.Type, strings.Join(service.Ports, ", ")))
	}
	return b.String()
}

// Loading renders a standard loading indicator screen.
// Outputs:
//   - string: the rendered loading screen layout
func Loading() string {
	return Header("Loading") + "Loading cluster data...\n"
}

// Error renders an error alert page displaying the error message.
// Inputs:
//   - err: the encountered error
//
// Outputs:
//   - string: the rendered error screen layout
func Error(err error) string {
	return Header("Error") + components.ErrorStyle.Render(err.Error()) + "\n\n" + components.MutedStyle.Render("Press r to retry or q to quit.") + "\n"
}

// Health colorizes a domain HealthStatus string with appropriate Lip Gloss styling.
// Inputs:
//   - status: the raw health status value
//
// Outputs:
//   - string: the color-coded styled status text
func Health(status domain.HealthStatus) string {
	switch status {
	case domain.HealthOK:
		return components.OKStyle.Render(string(status))
	case domain.HealthWarning:
		return components.WarnStyle.Render(string(status))
	case domain.HealthCritical:
		return components.CritStyle.Render(string(status))
	default:
		return components.MutedStyle.Render(string(status))
	}
}

func DetailLoading() string {
	return Header("Application Detail") + "Loading application detail...\n"
}

func InlineError(err error) string {
	return components.ErrorStyle.Render("Last refresh failed: "+err.Error()) + "\n" + components.MutedStyle.Render("Press r to retry.") + "\n"
}

func Refreshing() string {
	return components.MutedStyle.Render("Refreshing cluster data...") + "\n"
}

func Observability(view orchestrator.ObservabilityView) string {
	var b strings.Builder
	b.WriteString(Header("Observability"))
	b.WriteString(fmt.Sprintf("%-24s %-16s %-14s %-14s %-10s %-10s\n", "Application", "Namespace", "Infrastructure", "Operational", "Metrics", "Logs"))
	for _, item := range view.Applications {
		metrics, logs := "unavailable", "unavailable"
		if item.Snapshot.MetricsAvailable {
			metrics = "available"
		}
		if item.Snapshot.LogsAvailable {
			logs = "available"
		}
		b.WriteString(fmt.Sprintf("%-24s %-16s %-14s %-14s %-10s %-10s\n", item.Application.Name, item.Application.Namespace, string(item.Snapshot.InfrastructureHealth), string(item.Snapshot.OperationalHealth), metrics, logs))
	}
	if len(view.Applications) == 0 {
		b.WriteString(components.MutedStyle.Render("No applications found.") + "\n")
	}
	return b.String()
}
