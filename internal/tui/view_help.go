package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (m *Model) helpView() string {
	var content strings.Builder

	content.WriteString(headerStyle.Render("gh-ddupes - Keybindings"))
	content.WriteString("\n\n")

	bindings := []struct {
		Key    string
		Action string
	}{
		{"Navigation", ""},
		{"↑/↓ or j/k", "Navigate list"},
		{"gg", "Go to top"},
		{"G", "Go to bottom"},
		{"ctrl+g", "Toggle top/bottom"},
		{"ctrl+d", "Page down"},
		{"ctrl+u", "Page up"},
		{"#", "Jump to issue by number (paste supported)"},
		{"", ""},
		{"Filtering", ""},
		{"Tab", "Cycle filter (all/open/closed)"},
		{"/", "Search/filter issues"},
		{"", ""},
		{"Actions", ""},
		{"Enter", "Find duplicates / Expand duplicate details"},
		{"o", "Open issue in browser"},
		{"y", "Copy issue URL to clipboard"},
		{"", ""},
		{"Duplicate Actions (in duplicates view)", ""},
		{"Tab", "Switch focus between left/right panels"},
		{"b", "Toggle sidebar (source issue panel)"},
		{"Enter", "Expand/collapse duplicate details"},
		{"↑/↓ or j/k", "Scroll in focused panel"},
		{"d", "Mark selected as duplicate (add label)"},
		{"C", "Add comment linking to source issue"},
		{"x", "Close selected duplicate issue"},
		{"", ""},
		{"Refresh", ""},
		{"r", "Refresh open issues (background)"},
		{"R", "Full refresh of all issues (background)"},
		{"c", "Clear cache and rebuild"},
		{"", ""},
		{"Other", ""},
		{"esc", "Go back / Cancel selection"},
		{"?", "Show this help"},
		{"q / ctrl+c", "Quit"},
	}

	for _, b := range bindings {
		if b.Key == "" && b.Action == "" {
			content.WriteString("\n")
		} else if b.Action == "" {
			content.WriteString(fmt.Sprintf("  %s\n", lipgloss.NewStyle().Bold(true).Render(b.Key)))
		} else {
			content.WriteString(fmt.Sprintf("    %-15s  %s\n", b.Key, b.Action))
		}
	}

	content.WriteString("\n")
	content.WriteString(statusStyle.Render(m.statusBar()))

	return helpStyle.Render(content.String())
}
