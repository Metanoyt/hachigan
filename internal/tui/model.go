package tui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/hachigan/hachigan/internal/orchestrator"
	"github.com/hachigan/hachigan/internal/tui/screens"
	"github.com/hachigan/hachigan/internal/tui/state"
)

type Model struct {
	orchestrator orchestrator.Orchestrator
	refreshEvery time.Duration

	screen        state.Screen
	cursor        int
	err           error
	loading       bool
	refreshing    bool
	detailLoading bool

	overview      orchestrator.OverviewView
	apps          orchestrator.ApplicationsView
	appDetail     orchestrator.ApplicationDetailView
	cluster       orchestrator.ClusterInventoryView
	observability orchestrator.ObservabilityView
	initialized   bool
}

type dataLoadedMsg struct {
	overview      orchestrator.OverviewView
	apps          orchestrator.ApplicationsView
	cluster       orchestrator.ClusterInventoryView
	observability orchestrator.ObservabilityView
}

type detailLoadedMsg struct {
	detail orchestrator.ApplicationDetailView
}

type errMsg struct{ err error }
type refreshMsg struct{}

func New(orchestrator orchestrator.Orchestrator, refreshEvery time.Duration) Model {
	return Model{orchestrator: orchestrator, refreshEvery: refreshEvery, screen: state.ScreenOverview, loading: true}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.loadData, m.tick())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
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
		case "up", "k":
			if m.screen == state.ScreenApplications && m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.screen == state.ScreenApplications && m.cursor < len(m.apps.Applications)-1 {
				m.cursor++
			}
		case "enter":
			if m.screen == state.ScreenApplications && len(m.apps.Applications) > 0 {
				app := m.apps.Applications[m.cursor]
				m.screen = state.ScreenApplicationDetail
				m.detailLoading = true
				m.err = nil
				return m, m.loadDetail(app.Namespace, app.Name)
			}
		case "esc", "backspace":
			if m.screen == state.ScreenApplicationDetail {
				m.screen = state.ScreenApplications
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
		m.observability = msg.observability
		m.initialized = true
		m.loading = false
		m.refreshing = false
		m.err = nil
		if m.cursor >= len(m.apps.Applications) {
			m.cursor = max(0, len(m.apps.Applications)-1)
		}
	case detailLoadedMsg:
		m.appDetail = msg.detail
		m.detailLoading = false
		m.err = nil
	case errMsg:
		m.err = msg.err
		m.loading = false
		m.refreshing = false
		m.detailLoading = false
		m.initialized = true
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
			body = screens.ApplicationDetail(m.appDetail)
		}
	case state.ScreenCluster:
		body = screens.Cluster(m.cluster)
	case state.ScreenObservability:
		body = screens.Observability(m.observability)
	default:
		body = screens.Overview(m.overview)
	}

	if m.err != nil {
		body += "\n" + screens.InlineError(m.err)
	}
	if m.refreshing {
		body += "\n" + screens.Refreshing()
	}
	return body
}

func (m Model) loadData() tea.Msg {
	overview, apps, cluster, obs, err := m.orchestrator.Dashboard(context.Background())
	if err != nil {
		return errMsg{err: err}
	}
	return dataLoadedMsg{overview: overview, apps: apps, cluster: cluster, observability: obs}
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

func (m Model) tick() tea.Cmd {
	if m.refreshEvery <= 0 {
		return nil
	}
	return tea.Tick(m.refreshEvery, func(time.Time) tea.Msg { return refreshMsg{} })
}
