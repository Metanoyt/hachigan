package tui

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hachigan/hachigan/internal/domain"
	"github.com/hachigan/hachigan/internal/operations"
	"github.com/hachigan/hachigan/internal/orchestrator"
	"github.com/hachigan/hachigan/internal/providers/grafana"
	"github.com/hachigan/hachigan/internal/tui/screens"
	"github.com/hachigan/hachigan/internal/tui/state"
)

type Model struct {
	orchestrator orchestrator.Orchestrator
	refreshEvery time.Duration
	grafanaURL   string

	screen               state.Screen
	cursor               int
	detailCursor         int
	err                  error
	loading              bool
	refreshing           bool
	detailLoading        bool
	observabilityLoading bool
	observabilityLoaded  bool
	actionRunning        bool
	pendingAction        pendingAction
	actionMessage        string

	overview      orchestrator.OverviewView
	apps          orchestrator.ApplicationsView
	appDetail     orchestrator.ApplicationDetailView
	cluster       orchestrator.ClusterInventoryView
	observability orchestrator.ObservabilityView
	initialized   bool
}

type dataLoadedMsg struct {
	overview orchestrator.OverviewView
	apps     orchestrator.ApplicationsView
	cluster  orchestrator.ClusterInventoryView
}

type detailLoadedMsg struct {
	detail orchestrator.ApplicationDetailView
}

type observabilityLoadedMsg struct {
	view orchestrator.ObservabilityView
}

type actionDoneMsg struct {
	result operations.Result
	err    error
}

type errMsg struct{ err error }
type refreshMsg struct{}

type pendingAction struct {
	kind     actionKind
	workload domain.Workload
	replicas int
}

type actionKind string

const (
	actionNone      actionKind = ""
	actionRestart   actionKind = "restart"
	actionScale     actionKind = "scale"
	actionScaleZero actionKind = "scale-zero"
)

func New(orchestrator orchestrator.Orchestrator, refreshEvery time.Duration, grafanaEndpoint ...string) Model {
	model := Model{orchestrator: orchestrator, refreshEvery: refreshEvery, screen: state.ScreenOverview, loading: true}
	if len(grafanaEndpoint) > 0 {
		model.grafanaURL = grafanaEndpoint[0]
	}
	return model
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.loadData, m.tick())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.pendingAction.kind != actionNone {
			switch msg.String() {
			case "y", "Y":
				action := m.pendingAction
				m.pendingAction = pendingAction{}
				m.actionRunning = true
				m.actionMessage = ""
				return m, m.runAction(action)
			case "n", "N", "esc", "backspace":
				m.pendingAction = pendingAction{}
				m.actionMessage = "Action cancelled."
				return m, nil
			}
			return m, nil
		}
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "1":
			m.screen = state.ScreenOverview
		case "2":
			m.screen = state.ScreenApplications
		case "3":
			m.screen = state.ScreenCluster
		case "4":
			m.screen = state.ScreenObservability
			if m.initialized && !m.observabilityLoaded && !m.observabilityLoading {
				m.observabilityLoading = true
				return m, m.loadObservability(m.apps.Applications)
			}
		case "up", "k":
			if m.screen == state.ScreenApplications && m.cursor > 0 {
				m.cursor--
			} else if m.screen == state.ScreenApplicationDetail && m.detailCursor > 0 {
				m.detailCursor--
			}
		case "down", "j":
			if m.screen == state.ScreenApplications && m.cursor < len(m.apps.Applications)-1 {
				m.cursor++
			} else if m.screen == state.ScreenApplicationDetail && m.detailCursor < len(m.appDetail.Workloads)-1 {
				m.detailCursor++
			}
		case "enter":
			if m.screen == state.ScreenApplications && len(m.apps.Applications) > 0 {
				app := m.apps.Applications[m.cursor]
				m.screen = state.ScreenApplicationDetail
				m.detailLoading = true
				m.err = nil
				m.actionMessage = ""
				return m, m.loadDetail(app.Namespace, app.Name)
			}
		case "esc", "backspace":
			if m.screen == state.ScreenApplicationDetail {
				m.screen = state.ScreenApplications
			}
		case "x":
			if action, ok := m.selectedWorkloadAction(actionRestart, 0); ok {
				m.pendingAction = action
				m.actionMessage = ""
			}
		case "+":
			if action, ok := m.selectedWorkloadAction(actionScale, 1); ok {
				m.pendingAction = action
				m.actionMessage = ""
			}
		case "-":
			if action, ok := m.selectedWorkloadAction(actionScale, -1); ok {
				m.pendingAction = action
				m.actionMessage = ""
			}
		case "0":
			if action, ok := m.selectedWorkloadAction(actionScaleZero, 0); ok {
				m.pendingAction = action
				m.actionMessage = ""
			}
		case "r":
			m.refreshing = true
			m.err = nil
			return m, m.loadData
		}
	case dataLoadedMsg:
		m.overview = msg.overview
		m.apps = msg.apps
		m.cluster = msg.cluster
		m.initialized = true
		m.loading = false
		m.refreshing = false
		m.err = nil
		m.observability = orchestrator.ObservabilityView{}
		m.observabilityLoading = false
		m.observabilityLoaded = false
		if m.cursor >= len(m.apps.Applications) {
			m.cursor = max(0, len(m.apps.Applications)-1)
		}
		if m.screen == state.ScreenObservability {
			m.observabilityLoading = true
			return m, m.loadObservability(m.apps.Applications)
		}
	case detailLoadedMsg:
		m.appDetail = msg.detail
		m.detailLoading = false
		m.err = nil
		if m.detailCursor >= len(m.appDetail.Workloads) {
			m.detailCursor = max(0, len(m.appDetail.Workloads)-1)
		}
	case observabilityLoadedMsg:
		m.observability = msg.view
		m.observabilityLoading = false
		m.observabilityLoaded = true
		m.err = nil
	case errMsg:
		m.err = msg.err
		m.loading = false
		m.refreshing = false
		m.detailLoading = false
		m.observabilityLoading = false
		m.actionRunning = false
		m.initialized = true
	case actionDoneMsg:
		m.actionRunning = false
		if msg.err != nil {
			m.err = msg.err
			m.actionMessage = ""
			return m, nil
		}
		if !msg.result.Allowed {
			m.actionMessage = fmt.Sprintf("%s blocked for %s/%s: %s", msg.result.Action, msg.result.Target.Namespace, msg.result.Target.Name, msg.result.Message)
			return m, nil
		}
		m.actionMessage = fmt.Sprintf("%s %s/%s: %s", msg.result.Action, msg.result.Target.Namespace, msg.result.Target.Name, msg.result.Message)
		return m, m.loadDetail(m.appDetail.Application.Namespace, m.appDetail.Application.Name)
	case refreshMsg:
		m.refreshing = true
		return m, tea.Batch(m.loadData, m.tick())
	}
	return m, nil
}

func (m Model) View() string {
	if m.loading && !m.initialized {
		return screens.Loading()
	}
	if m.err != nil && !m.initialized {
		return screens.Error(m.err)
	}

	var body string
	switch m.screen {
	case state.ScreenApplications:
		body = screens.Applications(m.apps, m.cursor)
	case state.ScreenApplicationDetail:
		if m.detailLoading {
			body = screens.DetailLoading()
		} else {
			identity := m.appDetail.Application.Identity()
			interval := m.appDetail.Observability.Range
			link := grafana.ApplicationDashboardURL(m.grafanaURL, identity, interval)
			exploreLink := grafana.LogsExploreURLForIdentity(m.grafanaURL, identity, interval)
			traceLink := grafana.TracesExploreURL(m.grafanaURL, identity, interval)
			traceLinks := []string{link, exploreLink, traceLink}
			for _, trace := range m.appDetail.Observability.Traces {
				traceLinks = append(traceLinks, grafana.TraceIDExploreURL(m.grafanaURL, trace.TraceID, interval))
			}
			for _, log := range m.appDetail.Observability.Logs {
				if log.TraceID == "" {
					traceLinks = append(traceLinks, "")
				} else {
					traceLinks = append(traceLinks, grafana.TraceIDExploreURL(m.grafanaURL, log.TraceID, interval))
				}
			}
			body = screens.ApplicationDetail(m.appDetail, m.detailCursor, m.actionMessage, traceLinks...)
		}
	case state.ScreenCluster:
		body = screens.Cluster(m.cluster)
	case state.ScreenObservability:
		if m.observabilityLoading {
			body = screens.ObservabilityLoading()
		} else {
			body = screens.Observability(m.observability)
		}
	default:
		body = screens.Overview(m.overview)
	}

	if m.err != nil {
		body += "\n" + screens.InlineError(m.err)
	}
	if m.refreshing {
		body += "\n" + screens.Refreshing()
	}
	if m.actionRunning {
		body += "\n" + screens.ActionRunning()
	}
	if m.pendingAction.kind != actionNone {
		body += "\n" + screens.ConfirmAction(actionDescription(m.pendingAction))
	}
	return body
}

func (m Model) loadData() tea.Msg {
	overview, apps, cluster, err := m.orchestrator.DashboardInventory(context.Background())
	if err != nil {
		return errMsg{err: err}
	}
	return dataLoadedMsg{overview: overview, apps: apps, cluster: cluster}
}

func (m Model) loadObservability(apps []domain.Application) tea.Cmd {
	return func() tea.Msg {
		return observabilityLoadedMsg{view: m.orchestrator.ObservabilityFromApps(context.Background(), apps)}
	}
}

func (m Model) loadDetail(namespace, name string) tea.Cmd {
	return func() tea.Msg {
		detail, err := m.orchestrator.ApplicationDetail(context.Background(), namespace, name)
		if err != nil {
			return errMsg{err: err}
		}
		return detailLoadedMsg{detail: detail}
	}
}

func (m Model) runAction(action pendingAction) tea.Cmd {
	return func() tea.Msg {
		ref := domain.WorkloadRef{Name: action.workload.Name, Namespace: action.workload.Namespace, Kind: action.workload.Kind}
		var (
			result operations.Result
			err    error
		)
		switch action.kind {
		case actionRestart:
			result, err = m.orchestrator.RolloutRestart(context.Background(), ref)
		case actionScale, actionScaleZero:
			result, err = m.orchestrator.Scale(context.Background(), ref, action.replicas)
		default:
			err = fmt.Errorf("unknown action %q", action.kind)
		}
		return actionDoneMsg{result: result, err: err}
	}
}

func (m Model) selectedWorkloadAction(kind actionKind, delta int) (pendingAction, bool) {
	if m.screen != state.ScreenApplicationDetail || len(m.appDetail.Workloads) == 0 {
		return pendingAction{}, false
	}
	workload := m.appDetail.Workloads[m.detailCursor]
	replicas := workload.Desired + delta
	if kind == actionScaleZero {
		replicas = 0
	} else if replicas < 0 {
		replicas = 0
	}
	return pendingAction{kind: kind, workload: workload, replicas: replicas}, true
}

func actionDescription(action pendingAction) string {
	switch action.kind {
	case actionRestart:
		return fmt.Sprintf("restart %s %s/%s", action.workload.Kind, action.workload.Namespace, action.workload.Name)
	case actionScale, actionScaleZero:
		return fmt.Sprintf("scale %s %s/%s to %d replicas", action.workload.Kind, action.workload.Namespace, action.workload.Name, action.replicas)
	default:
		return "unknown action"
	}
}

func (m Model) tick() tea.Cmd {
	if m.refreshEvery <= 0 {
		return nil
	}
	return tea.Tick(m.refreshEvery, func(time.Time) tea.Msg { return refreshMsg{} })
}
