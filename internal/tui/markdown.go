package tui

import (
	"log"
	"strings"

	"github.com/charmbracelet/glamour"
)

func wrapText(text string, width int) string {
	if width <= 0 {
		return text
	}

	var result strings.Builder
	lines := strings.Split(text, "\n")

	for i, line := range lines {
		if i > 0 {
			result.WriteString("\n")
		}

		words := strings.Fields(line)
		lineLen := 0
		for j, word := range words {
			wordLen := len(word)
			if lineLen+wordLen+1 > width && lineLen > 0 {
				result.WriteString("\n")
				lineLen = 0
			}
			if j > 0 && lineLen > 0 {
				result.WriteString(" ")
				lineLen++
			}
			result.WriteString(word)
			lineLen += wordLen
		}
	}

	return result.String()
}

func (m *Model) getMarkdownRenderer(width int) *glamour.TermRenderer {
	if width < 20 {
		width = 20
	}

	if m.mdRenderer != nil && abs(m.mdRendererWidth-width) < 10 {
		return m.mdRenderer
	}

	r, err := glamour.NewTermRenderer(glamour.WithAutoStyle(), glamour.WithWordWrap(width))
	if err != nil {
		log.Printf("getMarkdownRenderer: failed to create renderer: %v", err)
		return nil
	}

	m.mdRenderer = r
	m.mdRendererWidth = width
	return r
}

func (m *Model) renderMarkdown(content string, width int) string {
	if content == "" {
		return ""
	}

	r := m.getMarkdownRenderer(width)
	if r == nil {
		return wrapText(content, width)
	}

	rendered, err := r.Render(content)
	if err != nil {
		return wrapText(content, width)
	}

	return strings.TrimSpace(rendered)
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func extractDigits(s string) string {
	var digits strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	return digits.String()
}
