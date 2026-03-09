package tui

import (
	"log"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/mchisolm0/gh-ddupes/internal/app"
	"github.com/mchisolm0/gh-ddupes/internal/domain"
)

const (
	defaultWidth  = 80
	defaultHeight = 30
)

type Model struct {
	issueBrowserState
	duplicatesState
	progressState
	statusState
	windowState
	integrationState
}

func NewModel(service *app.Service, repo domain.RepoRef, options app.Options) (*Model, error) {
	log.Printf("NewModel: starting for %s/%s", repo.Owner, repo.Name)

	m := &Model{
		issueBrowserState: issueBrowserState{
			filterMode: FilterOpen,
		},
		progressState: progressState{
			spinner:         spinner.New(spinner.WithSpinner(spinner.Dot)),
			semanticEnabled: options.SemanticSearch,
		},
		windowState: windowState{
			currentScreen: loadingScreen,
			width:         defaultWidth,
			height:        defaultHeight,
		},
		integrationState: integrationState{
			service:   service,
			owner:     repo.Owner,
			repo:      repo.Name,
			help:      help.New(),
			appEvents: make(chan tea.Msg, 128),
			options:   options,
		},
	}

	m.semanticProvider = service.SemanticProviderName()

	return m, nil
}

func (m *Model) Close() {
	if m.service != nil {
		_ = m.service.Close()
	}
}

func (m *Model) Init() tea.Cmd {
	log.Printf("Init: starting for %s/%s", m.owner, m.repo)

	return tea.Batch(
		m.spinner.Tick,
		m.startStartup(),
		m.progressTick(),
	)
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return m.updateModel(msg)
}

func (m *Model) View() string {
	return m.renderView()
}
