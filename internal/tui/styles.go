package tui

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/mchisolm0/gh-ddupes/internal/tui/theme"
)

var th = theme.DefaultTheme()

var (
	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(th.FocusBorder).
			Margin(1, 2, 0, 2)

	statusStyle = lipgloss.NewStyle().
			Foreground(th.SecondaryText).
			Margin(0, 2, 1, 2)

	errorStyle = lipgloss.NewStyle().
			Foreground(th.ErrorText).
			Margin(1, 2)

	helpStyle = lipgloss.NewStyle().
			Foreground(th.FaintText).
			Margin(1, 2)

	panelBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(th.PrimaryBorder).
				Padding(0, 1)

	panelTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(th.FocusBorder).
			MarginBottom(1)

	labelStyle = lipgloss.NewStyle().
			Foreground(th.LabelText).
			Background(th.LabelBackground).
			Padding(0, 1).
			MarginRight(1)

	openLabelStyle = lipgloss.NewStyle().
			Foreground(th.InverseText).
			Background(th.OpenState).
			Padding(0, 1).
			MarginRight(1)

	closedLabelStyle = lipgloss.NewStyle().
				Foreground(th.InverseText).
				Background(th.ClosedState).
				Padding(0, 1).
				MarginRight(1)

	metaStyle = lipgloss.NewStyle().
			Foreground(th.SecondaryText)

	similarityHighStyle = lipgloss.NewStyle().
				Foreground(th.SimilarityHigh).
				Bold(true)

	similarityMedStyle = lipgloss.NewStyle().
				Foreground(th.SimilarityMedium)

	similarityLowStyle = lipgloss.NewStyle().
				Foreground(th.SimilarityLow)

	actionHintStyle = lipgloss.NewStyle().
			Foreground(th.FaintText).
			Italic(true)

	toastSuccessStyle = lipgloss.NewStyle().
				Foreground(th.SuccessText).
				Bold(true)

	toastWarningStyle = lipgloss.NewStyle().
				Foreground(th.WarningText).
				Bold(true)

	toastErrorStyle = lipgloss.NewStyle().
			Foreground(th.ErrorText).
			Bold(true)
)

func renderLabel(label Label) string {
	if label.Color == "" {
		return labelStyle.Render(label.Name)
	}

	bg := lipgloss.Color("#" + label.Color)
	fg := getContrastColor(label.Color)

	style := lipgloss.NewStyle().
		Background(bg).
		Foreground(fg).
		Padding(0, 1)

	return style.Render(label.Name)
}

func getContrastColor(hexColor string) lipgloss.Color {
	if len(hexColor) != 6 {
		return lipgloss.Color("#000000")
	}

	r := hexToInt(hexColor[0:2])
	g := hexToInt(hexColor[2:4])
	b := hexToInt(hexColor[4:6])

	luminance := (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 255.0
	if luminance > 0.5 {
		return lipgloss.Color("#000000")
	}
	return lipgloss.Color("#ffffff")
}

func hexToInt(hex string) int {
	var result int
	for _, c := range hex {
		result *= 16
		switch {
		case c >= '0' && c <= '9':
			result += int(c - '0')
		case c >= 'a' && c <= 'f':
			result += int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			result += int(c-'A') + 10
		}
	}
	return result
}
