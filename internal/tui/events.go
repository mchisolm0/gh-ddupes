package tui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mchisolm0/gh-ddupes/internal/app"
)

type progressTickMsg struct{}

type statusMessageMsg struct {
	Message string
}

type appEventMsg struct {
	event app.Event
}

func (m *Model) progressTick() tea.Cmd {
	return func() tea.Msg {
		time.Sleep(100 * time.Millisecond)
		return progressTickMsg{}
	}
}

func (m *Model) watchEvents(events <-chan app.Event) {
	go func() {
		for event := range events {
			select {
			case m.appEvents <- appEventMsg{event: event}:
			default:
			}
		}
	}()
}
