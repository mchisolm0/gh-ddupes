// Package table provides a flexible table component for displaying tabular data.
package table

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mchisolm0/gh-ddupes/internal/tui/context"
)

// Column defines a table column.
type Column struct {
	Title  string
	Width  int  // Fixed width (0 means auto/grow)
	Grow   bool // If true, this column gets remaining space
	Hidden bool // If true, column is not rendered
}

// Row represents a table row with cell values.
type Row struct {
	ID    string   // Unique identifier
	Cells []string // Cell values (one per column)
	Data  any      // Optional associated data
}

// Model represents the table state.
type Model struct {
	ctx *context.ProgramContext

	columns []Column
	rows    []Row

	// Selection
	selectedIndex int
	topIndex      int // First visible row
	visibleCount  int // Number of rows that fit

	// Dimensions
	width  int
	height int

	// Computed column widths
	computedWidths []int
}

// New creates a new table with the given columns.
func New(columns []Column) Model {
	return Model{
		columns:       columns,
		selectedIndex: 0,
	}
}

// SetContext sets the program context for styling.
func (m *Model) SetContext(ctx *context.ProgramContext) {
	m.ctx = ctx
}

// SetColumns updates the columns.
func (m *Model) SetColumns(columns []Column) {
	m.columns = columns
	m.computeColumnWidths()
}

// SetRows sets the table rows.
func (m *Model) SetRows(rows []Row) {
	m.rows = rows
	m.selectedIndex = 0
	m.topIndex = 0
	m.computeVisibleCount()
}

// SetSize updates the table dimensions.
func (m *Model) SetSize(width, height int) {
	m.width = width
	m.height = height
	m.computeColumnWidths()
	m.computeVisibleCount()
}

// computeColumnWidths calculates the actual width for each column.
func (m *Model) computeColumnWidths() {
	if len(m.columns) == 0 {
		m.computedWidths = nil
		return
	}

	m.computedWidths = make([]int, len(m.columns))

	// First pass: count fixed widths and growing columns
	fixedTotal := 0
	growCount := 0
	for i, col := range m.columns {
		if col.Hidden {
			m.computedWidths[i] = 0
			continue
		}
		if col.Width > 0 {
			m.computedWidths[i] = col.Width
			fixedTotal += col.Width
		} else if col.Grow {
			growCount++
		}
	}

	// Account for spacing between columns (1 char each)
	visibleCols := 0
	for _, col := range m.columns {
		if !col.Hidden {
			visibleCols++
		}
	}
	spacing := visibleCols - 1
	if spacing < 0 {
		spacing = 0
	}

	// Calculate remaining width for growing columns
	remaining := m.width - fixedTotal - spacing
	if remaining < 0 {
		remaining = 0
	}

	// Distribute remaining space to growing columns
	if growCount > 0 {
		growWidth := remaining / growCount
		extraWidth := remaining % growCount
		for i, col := range m.columns {
			if col.Hidden {
				continue
			}
			if col.Grow && col.Width == 0 {
				m.computedWidths[i] = growWidth
				if extraWidth > 0 {
					m.computedWidths[i]++
					extraWidth--
				}
			}
		}
	}
}

// computeVisibleCount calculates how many rows fit in the available height.
func (m *Model) computeVisibleCount() {
	// Subtract 2 for header and separator line
	available := m.height - 2
	if available < 1 {
		available = 1
	}
	m.visibleCount = available
}

// SelectedIndex returns the index of the selected row.
func (m *Model) SelectedIndex() int {
	return m.selectedIndex
}

// SelectedRow returns the selected row, or nil if no selection.
func (m *Model) SelectedRow() *Row {
	if m.selectedIndex < 0 || m.selectedIndex >= len(m.rows) {
		return nil
	}
	return &m.rows[m.selectedIndex]
}

// RowCount returns the total number of rows.
func (m *Model) RowCount() int {
	return len(m.rows)
}

// NextRow moves selection down.
func (m *Model) NextRow() {
	if len(m.rows) == 0 || m.selectedIndex >= len(m.rows)-1 {
		return
	}

	m.selectedIndex++

	// Scroll if needed
	if m.selectedIndex >= m.topIndex+m.visibleCount {
		m.topIndex++
	}
}

// PrevRow moves selection up.
func (m *Model) PrevRow() {
	if len(m.rows) == 0 || m.selectedIndex <= 0 {
		return
	}

	m.selectedIndex--

	// Scroll if needed
	if m.selectedIndex < m.topIndex {
		m.topIndex--
	}
}

// GoToTop moves selection to the first row.
func (m *Model) GoToTop() {
	m.selectedIndex = 0
	m.topIndex = 0
}

// GoToBottom moves selection to the last row.
func (m *Model) GoToBottom() {
	if len(m.rows) == 0 {
		return
	}
	m.selectedIndex = len(m.rows) - 1
	m.topIndex = max(0, m.selectedIndex-m.visibleCount+1)
}

// PageDown moves down by one page.
func (m *Model) PageDown() {
	m.selectedIndex += m.visibleCount
	if m.selectedIndex >= len(m.rows) {
		m.selectedIndex = len(m.rows) - 1
	}
	m.ensureVisible()
}

// PageUp moves up by one page.
func (m *Model) PageUp() {
	m.selectedIndex -= m.visibleCount
	if m.selectedIndex < 0 {
		m.selectedIndex = 0
	}
	m.ensureVisible()
}

// ensureVisible adjusts topIndex so selected row is visible.
func (m *Model) ensureVisible() {
	if m.selectedIndex < m.topIndex {
		m.topIndex = m.selectedIndex
	}
	if m.selectedIndex >= m.topIndex+m.visibleCount {
		m.topIndex = m.selectedIndex - m.visibleCount + 1
	}
}

// Update handles messages.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "j", "down":
			m.NextRow()
		case "k", "up":
			m.PrevRow()
		case "g":
			m.GoToTop()
		case "G":
			m.GoToBottom()
		case "ctrl+d":
			m.PageDown()
		case "ctrl+u":
			m.PageUp()
		}
	}
	return m, nil
}

// View renders the table.
func (m Model) View() string {
	if m.ctx == nil || len(m.columns) == 0 {
		return ""
	}

	styles := m.ctx.Styles
	var lines []string

	// Render header
	header := m.renderRow(-1, nil, styles.Table.Header)
	lines = append(lines, header)

	// Render separator
	var sepParts []string
	for i, width := range m.computedWidths {
		if m.columns[i].Hidden || width == 0 {
			continue
		}
		sepParts = append(sepParts, strings.Repeat("─", width))
	}
	separator := styles.Table.Header.Render(strings.Join(sepParts, "─"))
	lines = append(lines, separator)

	// Render visible rows
	endIndex := m.topIndex + m.visibleCount
	if endIndex > len(m.rows) {
		endIndex = len(m.rows)
	}

	for i := m.topIndex; i < endIndex; i++ {
		row := &m.rows[i]
		isSelected := i == m.selectedIndex

		var style lipgloss.Style
		if isSelected {
			style = styles.Table.SelectedRow
		} else {
			style = lipgloss.NewStyle()
		}

		line := m.renderRow(i, row, style)
		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

// renderRow renders a single row (or header if rowIndex is -1).
func (m *Model) renderRow(rowIndex int, row *Row, baseStyle lipgloss.Style) string {
	var cells []string

	for i, col := range m.columns {
		if col.Hidden || m.computedWidths[i] == 0 {
			continue
		}

		width := m.computedWidths[i]
		var cellContent string

		if rowIndex < 0 {
			// Header row
			cellContent = col.Title
		} else if row != nil && i < len(row.Cells) {
			cellContent = row.Cells[i]
		}

		// Truncate if too long
		if len(cellContent) > width {
			cellContent = cellContent[:width-1] + "…"
		}

		// Pad to width
		cellContent = padRight(cellContent, width)
		cells = append(cells, cellContent)
	}

	return baseStyle.Render(strings.Join(cells, " "))
}

// padRight pads a string to the given width with spaces.
func padRight(s string, width int) string {
	if len(s) >= width {
		return s
	}
	return s + strings.Repeat(" ", width-len(s))
}

// ScrollPercent returns the scroll position as a percentage (0-100).
func (m *Model) ScrollPercent() int {
	if len(m.rows) <= m.visibleCount {
		return 100
	}
	maxTop := len(m.rows) - m.visibleCount
	if maxTop <= 0 {
		return 100
	}
	return m.topIndex * 100 / maxTop
}
