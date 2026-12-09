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
func ApplicationDetail(view orchestrator.ApplicationDetailView, cursor int, actionMessage string, grafanaLinks ...string) string {
	var b strings.Builder
	b.WriteString(Header("Application Detail"))
	b.WriteString(fmt.Sprintf("%s/%s  health=%s\n\n", view.Application.Namespace, view.Application.Name, Health(view.Application.Health)))
	if actionMessage != "" {
		b.WriteString(components.OKStyle.Render(actionMessage) + "\n\n")
	}
	b.WriteString(components.TitleStyle.Render("Observability") + "\n")
	b.WriteString(fmt.Sprintf("Infrastructure: %s  Operational: %s\n", Health(view.Observability.InfrastructureHealth), string(view.Observability.OperationalHealth)))
	if !view.Observability.Range.From.IsZero() && !view.Observability.Range.To.IsZero() {
		b.WriteString(fmt.Sprintf("Time range: %s to %s (UTC)\n", view.Observability.Range.From.Format("15:04:05"), view.Observability.Range.To.Format("15:04:05")))
	}
	if view.Observability.Profile != "" {
		b.WriteString(fmt.Sprintf("Metrics profile: %s\n", view.Observability.Profile))
	}
	if view.Observability.MetricsError != "" {
		b.WriteString(components.MutedStyle.Render("Metrics: "+view.Observability.MetricsError) + "\n")
	}
	if view.Observability.LogsError != "" {
		b.WriteString(components.MutedStyle.Render("Logs: "+view.Observability.LogsError) + "\n")
	}
	for _, metric := range view.Observability.Metrics {
		if metric.Available {
			b.WriteString(fmt.Sprintf("%-14s %8.3f %s\n", metric.Label, metric.Value, metric.Unit))
		} else {
			reason := metric.Error
			if reason == "" {
				reason = "no matching series in this time range or capability unsupported"
			}
			b.WriteString(fmt.Sprintf("%-14s unavailable (%s)\n", metric.Label, reason))
		}
	}
	if view.Observability.MetricsAvailable && len(view.Observability.Metrics) == 0 {
		b.WriteString(components.MutedStyle.Render("Metrics: query succeeded, but no supported application metric series were found in the time range.") + "\n")
	}
	if len(view.Observability.Logs) > 0 {
		b.WriteString("Recent Logs\n")
		for i, log := range view.Observability.Logs {
			line := fmt.Sprintf("%s %s", log.Timestamp.Format("15:04:05"), log.Message)
			linkIndex := 3 + len(view.Observability.Traces) + i
			if log.TraceID != "" {
				line += " [trace " + log.TraceID + "]"
				if linkIndex < len(grafanaLinks) && grafanaLinks[linkIndex] != "" {
					line += " " + grafanaLinks[linkIndex]
				}
			}
			b.WriteString(line + "\n")
		}
	} else if view.Observability.LogsAvailable {
		b.WriteString(components.MutedStyle.Render(fmt.Sprintf("Recent Logs: no matching entries in the last %s. Check namespace enrollment and workload log output.", view.Observability.Lookback)) + "\n")
	} else {
		b.WriteString(components.MutedStyle.Render("Recent Logs: unavailable; check the Loki connection or query error above.") + "\n")
	}
	b.WriteString("\n")
	if len(grafanaLinks) > 0 && grafanaLinks[0] != "" {
		b.WriteString(components.TitleStyle.Render("Grafana") + "\n")
		b.WriteString(components.MutedStyle.Render("Service dashboard (namespace/app and last hour): "+grafanaLinks[0]) + "\n")
		if len(grafanaLinks) > 1 && grafanaLinks[1] != "" {
			b.WriteString(components.MutedStyle.Render("Logs in Explore (namespace/app and last hour): "+grafanaLinks[1]) + "\n")
		}
		if len(grafanaLinks) > 2 && grafanaLinks[2] != "" {
			b.WriteString(components.MutedStyle.Render("Traces in Explore (service.name and selected range): "+grafanaLinks[2]) + "\n")
		}
		b.WriteString("\n")
	}
	if view.Observability.TracesError != "" {
		b.WriteString(components.MutedStyle.Render("Traces: "+view.Observability.TracesError) + "\n")
	} else if view.Observability.TracesAvailable {
		b.WriteString("Recent Traces\n")
		if len(view.Observability.Traces) == 0 {
			b.WriteString(components.MutedStyle.Render("No matching trace data in the selected range. Check workload SDK/exporter configuration, collector OTLP reception, and Tempo ingestion.") + "\n")
		}
		for i, trace := range view.Observability.Traces {
			line := fmt.Sprintf("%s %-24s %-32s %s", trace.Start.Format("15:04:05"), trace.TraceID, trace.Operation, trace.Duration)
			if i+3 < len(grafanaLinks) && grafanaLinks[i+3] != "" {
				line += "  " + grafanaLinks[i+3]
			}
			b.WriteString(line + "\n")
		}
	}
	b.WriteString(components.TitleStyle.Render("GitOps") + "\n")
	if view.GitOps.Error != "" {
		b.WriteString(components.MutedStyle.Render(view.GitOps.Error) + "\n")
	} else if len(view.GitOps.Applications) == 0 {
		b.WriteString(components.MutedStyle.Render("No matching ArgoCD application found.") + "\n")
	} else {
		for _, app := range view.GitOps.Applications {
			b.WriteString(fmt.Sprintf("%-24s project=%-12s sync=%-10s health=%-12s rev=%s\n", app.Name, firstNonEmpty(app.Project, "unknown"), app.Sync, app.Health, shortRevision(app.Revision)))
			if app.Repository != "" || app.Path != "" {
				source := app.Repository
				if app.Path != "" {
					source += "//" + app.Path
				}
				b.WriteString(components.MutedStyle.Render("  source: "+source+" @ "+firstNonEmpty(app.TargetRevision, "unknown")) + "\n")
			}
			if app.DestinationServer != "" {
				b.WriteString(components.MutedStyle.Render("  destination: "+app.DestinationServer) + "\n")
			}
		}
	}
	b.WriteString("\n" + components.TitleStyle.Render("Istio Mesh Traffic (proxy telemetry)") + "\n")
	if view.Observability.Mesh.Error != "" && len(view.Observability.Mesh.Signals) == 0 {
		b.WriteString(components.MutedStyle.Render(view.Observability.Mesh.Error) + "\n")
	} else {
		for _, signal := range view.Observability.Mesh.Signals {
			if signal.Available {
				b.WriteString(fmt.Sprintf("%-18s %8.3f %s\n", signal.Name, signal.Value, signal.Unit))
			} else {
				b.WriteString(components.MutedStyle.Render(fmt.Sprintf("%s unavailable: %s\n", signal.Name, signal.Error)))
			}
		}
	}
	b.WriteString("\n")
	b.WriteString(components.TitleStyle.Render("Workloads") + "\n")
	for i, workload := range view.Workloads {
		line := fmt.Sprintf("%-12s %-28s %s %d/%d ready restarts=%d", workload.Kind, workload.Name, Health(workload.Health), workload.Ready, workload.Desired, workload.Restarts)
		if i == cursor {
			b.WriteString(components.SelectedStyle.Render(line) + "\n")
		} else {
			b.WriteString(line + "\n")
		}
	}
	if len(view.Workloads) == 0 {
		b.WriteString(components.MutedStyle.Render("No workloads linked to this application.") + "\n")
	}
	if len(view.Rollouts) > 0 {
		b.WriteString("\n" + components.TitleStyle.Render("Rollout Status") + "\n")
		for _, rollout := range view.Rollouts {
			state := "progressing"
			if rollout.Complete {
				state = "complete"
			}
			b.WriteString(fmt.Sprintf("%-12s %-28s %-12s %d/%d updated %d/%d ready  %s\n", rollout.Target.Kind, rollout.Target.Name, state, rollout.Updated, rollout.Desired, rollout.Ready, rollout.Desired, rollout.Message))
		}
	}
	b.WriteString("\n" + components.TitleStyle.Render("Services") + "\n")
	for _, service := range view.Services {
		b.WriteString(fmt.Sprintf("%-28s %-12s %-16s %s\n", service.Name, service.Type, service.ClusterIP, strings.Join(service.Ports, ", ")))
	}
	if len(view.Services) == 0 {
		b.WriteString(components.MutedStyle.Render("No services linked to this application.") + "\n")
	}
	b.WriteString("\n" + components.MutedStyle.Render("Use up/down to select workload. [x] restart  [+/-] scale  [0] scale to zero. Actions require y/n confirmation. Press esc/backspace to return.") + "\n")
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

func ActionRunning() string {
	return components.MutedStyle.Render("Running action...") + "\n"
}

func ConfirmAction(description string) string {
	return components.WarnStyle.Render("Confirm action: "+description) + "\n" + components.MutedStyle.Render("Press y to confirm or n/esc to cancel.") + "\n"
}

func Observability(view orchestrator.ObservabilityView) string {
	var b strings.Builder
	b.WriteString(Header("Observability"))
	b.WriteString(fmt.Sprintf("%-24s %-16s %-14s %-14s %-10s %-10s %-24s\n", "Application", "Namespace", "Infrastructure", "Operational", "Metrics", "Logs", "Profile/Error"))
	for _, item := range view.Applications {
		metrics, logs := "unavailable", "unavailable"
		if item.Snapshot.MetricsAvailable {
			metrics = "available"
		}
		if item.Snapshot.LogsAvailable {
			logs = "available"
		}
		status := item.Snapshot.Profile
		if status == "" {
			status = firstNonEmpty(item.Snapshot.MetricsError, item.Snapshot.LogsError)
		}
		b.WriteString(fmt.Sprintf("%-24s %-16s %-14s %-14s %-10s %-10s %-24s\n", item.Application.Name, item.Application.Namespace, string(item.Snapshot.InfrastructureHealth), string(item.Snapshot.OperationalHealth), metrics, logs, truncate(status, 24)))
	}
	if len(view.Applications) == 0 {
		b.WriteString(components.MutedStyle.Render("No applications found.") + "\n")
	}
	return b.String()
}

func ObservabilityLoading() string {
	return Header("Observability") + "Loading observability data...\n"
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	if max <= 1 {
		return value[:max]
	}
	return value[:max-1] + "."
}

func shortRevision(value string) string {
	if value == "" {
		return "unknown"
	}
	if len(value) <= 8 {
		return value
	}
	return value[:8]
}
