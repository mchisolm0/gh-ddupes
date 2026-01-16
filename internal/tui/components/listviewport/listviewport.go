// Package listviewport provides a scroll-aware list viewport component.
// Unlike a simple viewport, it tracks which items are visible and ensures
// the selected item is always in view when navigating with j/k.
package listviewport

import (
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mchisolm0/gh-ddupes/internal/tui/context"
)

// Item represents a single item in the list viewport.
type Item interface {
	// Render returns the rendered string for this item.
	// The width parameter is the available width for rendering.
	// The selected parameter indicates if this item is currently selected.
	Render(width int, selected bool, ctx *context.ProgramContext) string
}

// Model represents the list viewport state.
type Model struct {
	viewport viewport.Model
	items    []Item
	ctx      *context.ProgramContext

	// Selection tracking
	currIndex    int // Currently selected item index
	topIndex     int // First visible item index
	bottomIndex  int // Last visible item index
	itemHeight   int // Height of each item in lines
	visibleCount int // Number of items that fit in the viewport

	// Dimensions
	width  int
	height int
}

// New creates a new list viewport with the given dimensions and item height.
func New(width, height, itemHeight int) Model {
	vp := viewport.New(width, height)
	vp.Style = lipgloss.NewStyle()

	m := Model{
		viewport:   vp,
		itemHeight: itemHeight,
		width:      width,
		height:     height,
	}
	m.recalculateVisibleCount()
	return m
}

// SetContext sets the program context for styling.
func (m *Model) SetContext(ctx *context.ProgramContext) {
	m.ctx = ctx
}

// SetItems sets the items to display and resets selection to the first item.
func (m *Model) SetItems(items []Item) {
	m.items = items
	m.currIndex = 0
	m.topIndex = 0
	m.recalculateVisibleCount()
	m.updateContent()
}

// SetSize updates the viewport dimensions.
func (m *Model) SetSize(width, height int) {
	m.width = width
	m.height = height
	m.viewport.Width = width
	m.viewport.Height = height
	m.recalculateVisibleCount()
	m.ensureSelectionVisible()
	m.updateContent()
}

// SetItemHeight changes the height of each item and recalculates visible count.
func (m *Model) SetItemHeight(height int) {
	m.itemHeight = height
	m.recalculateVisibleCount()
	m.ensureSelectionVisible()
	m.updateContent()
}

// recalculateVisibleCount updates how many items fit in the viewport.
func (m *Model) recalculateVisibleCount() {
	if m.itemHeight <= 0 {
		m.visibleCount = 0
		return
	}
	m.visibleCount = m.height / m.itemHeight
	if m.visibleCount < 1 {
		m.visibleCount = 1
	}
	m.bottomIndex = m.topIndex + m.visibleCount - 1
	if m.bottomIndex >= len(m.items) {
		m.bottomIndex = len(m.items) - 1
	}
}

// CurrIndex returns the index of the currently selected item.
func (m *Model) CurrIndex() int {
	return m.currIndex
}

// SelectedItem returns the currently selected item, or nil if no items.
func (m *Model) SelectedItem() Item {
	if m.currIndex < 0 || m.currIndex >= len(m.items) {
		return nil
	}
	return m.items[m.currIndex]
}

// ItemCount returns the total number of items.
func (m *Model) ItemCount() int {
	return len(m.items)
}

// NextItem moves selection to the next item, scrolling if necessary.
func (m *Model) NextItem() {
	if len(m.items) == 0 || m.currIndex >= len(m.items)-1 {
		return
	}

	m.currIndex++

	// If selection is now below visible area, scroll down
	if m.currIndex > m.bottomIndex {
		m.topIndex++
		m.bottomIndex++
	}

	m.updateContent()
}

// PrevItem moves selection to the previous item, scrolling if necessary.
func (m *Model) PrevItem() {
	if len(m.items) == 0 || m.currIndex <= 0 {
		return
	}

	m.currIndex--

	// If selection is now above visible area, scroll up
	if m.currIndex < m.topIndex {
		m.topIndex--
		m.bottomIndex--
	}

	m.updateContent()
}

// GoToTop moves selection to the first item.
func (m *Model) GoToTop() {
	if len(m.items) == 0 {
		return
	}
	m.currIndex = 0
	m.topIndex = 0
	m.bottomIndex = m.visibleCount - 1
	if m.bottomIndex >= len(m.items) {
		m.bottomIndex = len(m.items) - 1
	}
	m.updateContent()
}

// GoToBottom moves selection to the last item.
func (m *Model) GoToBottom() {
	if len(m.items) == 0 {
		return
	}
	m.currIndex = len(m.items) - 1
	m.bottomIndex = m.currIndex
	m.topIndex = m.bottomIndex - m.visibleCount + 1
	if m.topIndex < 0 {
		m.topIndex = 0
	}
	m.updateContent()
}

// PageDown moves down by one page.
func (m *Model) PageDown() {
	if len(m.items) == 0 {
		return
	}

	// Move by visible count
	m.currIndex += m.visibleCount
	if m.currIndex >= len(m.items) {
		m.currIndex = len(m.items) - 1
	}

	m.ensureSelectionVisible()
	m.updateContent()
}

// PageUp moves up by one page.
func (m *Model) PageUp() {
	if len(m.items) == 0 {
		return
	}

	// Move by visible count
	m.currIndex -= m.visibleCount
	if m.currIndex < 0 {
		m.currIndex = 0
	}

	m.ensureSelectionVisible()
	m.updateContent()
}

// ensureSelectionVisible adjusts the visible window to include the selection.
func (m *Model) ensureSelectionVisible() {
	if len(m.items) == 0 {
		return
	}

	// If selection is above visible area
	if m.currIndex < m.topIndex {
		m.topIndex = m.currIndex
		m.bottomIndex = m.topIndex + m.visibleCount - 1
	}

	// If selection is below visible area
	if m.currIndex > m.bottomIndex {
		m.bottomIndex = m.currIndex
		m.topIndex = m.bottomIndex - m.visibleCount + 1
	}

	// Bounds checking
	if m.topIndex < 0 {
		m.topIndex = 0
	}
	if m.bottomIndex >= len(m.items) {
		m.bottomIndex = len(m.items) - 1
	}
}

// updateContent renders the visible items and sets the viewport content.
func (m *Model) updateContent() {
	if len(m.items) == 0 {
		m.viewport.SetContent("")
		return
	}

	var lines []string

	// Render visible items
	end := m.bottomIndex + 1
	if end > len(m.items) {
		end = len(m.items)
	}

	for i := m.topIndex; i < end; i++ {
		selected := i == m.currIndex
		rendered := m.items[i].Render(m.width, selected, m.ctx)
		lines = append(lines, rendered)
	}

	m.viewport.SetContent(strings.Join(lines, "\n"))
}

// Update handles messages and returns the updated model and any commands.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "j", "down":
			m.NextItem()
			return m, nil
		case "k", "up":
			m.PrevItem()
			return m, nil
		case "g":
			m.GoToTop()
			return m, nil
		case "G":
			m.GoToBottom()
			return m, nil
		case "ctrl+d":
			m.PageDown()
			return m, nil
		case "ctrl+u":
			m.PageUp()
			return m, nil
		}
	}
	return m, nil
}

// View returns the rendered viewport.
func (m Model) View() string {
	return m.viewport.View()
}

// ScrollPercent returns the scroll position as a percentage (0-100).
func (m *Model) ScrollPercent() int {
	if len(m.items) <= m.visibleCount {
		return 100
	}
	maxTop := len(m.items) - m.visibleCount
	if maxTop <= 0 {
		return 100
	}
	return m.topIndex * 100 / maxTop
}
