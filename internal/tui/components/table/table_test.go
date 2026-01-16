package table

import (
	"testing"
)

func TestNew(t *testing.T) {
	cols := []Column{
		{Title: "ID", Width: 5},
		{Title: "Name", Grow: true},
		{Title: "Status", Width: 10},
	}

	m := New(cols)

	if len(m.columns) != 3 {
		t.Errorf("expected 3 columns, got %d", len(m.columns))
	}
}

func TestSetRows(t *testing.T) {
	cols := []Column{
		{Title: "ID", Width: 5},
		{Title: "Name", Grow: true},
	}

	m := New(cols)
	m.SetSize(80, 20)

	rows := []Row{
		{ID: "1", Cells: []string{"1", "Alice"}},
		{ID: "2", Cells: []string{"2", "Bob"}},
		{ID: "3", Cells: []string{"3", "Charlie"}},
	}

	m.SetRows(rows)

	if m.RowCount() != 3 {
		t.Errorf("expected 3 rows, got %d", m.RowCount())
	}
	if m.SelectedIndex() != 0 {
		t.Errorf("expected selectedIndex 0, got %d", m.SelectedIndex())
	}
}

func TestRowNavigation(t *testing.T) {
	cols := []Column{
		{Title: "ID", Width: 5},
	}

	m := New(cols)
	m.SetSize(80, 20)

	rows := make([]Row, 10)
	for i := 0; i < 10; i++ {
		rows[i] = Row{ID: string(rune('0' + i)), Cells: []string{string(rune('0' + i))}}
	}
	m.SetRows(rows)

	// Test NextRow
	m.NextRow()
	if m.SelectedIndex() != 1 {
		t.Errorf("after NextRow: expected 1, got %d", m.SelectedIndex())
	}

	// Test PrevRow
	m.PrevRow()
	if m.SelectedIndex() != 0 {
		t.Errorf("after PrevRow: expected 0, got %d", m.SelectedIndex())
	}

	// Test PrevRow at start
	m.PrevRow()
	if m.SelectedIndex() != 0 {
		t.Errorf("PrevRow at start: expected 0, got %d", m.SelectedIndex())
	}

	// Test GoToBottom
	m.GoToBottom()
	if m.SelectedIndex() != 9 {
		t.Errorf("after GoToBottom: expected 9, got %d", m.SelectedIndex())
	}

	// Test NextRow at end
	m.NextRow()
	if m.SelectedIndex() != 9 {
		t.Errorf("NextRow at end: expected 9, got %d", m.SelectedIndex())
	}

	// Test GoToTop
	m.GoToTop()
	if m.SelectedIndex() != 0 {
		t.Errorf("after GoToTop: expected 0, got %d", m.SelectedIndex())
	}
}

func TestColumnWidthCalculation(t *testing.T) {
	cols := []Column{
		{Title: "Fixed", Width: 10},
		{Title: "Grow1", Grow: true},
		{Title: "Grow2", Grow: true},
	}

	m := New(cols)
	m.SetSize(100, 20) // 100 width

	// Fixed column = 10
	// Spacing between 3 cols = 2
	// Remaining for 2 grow cols = 100 - 10 - 2 = 88
	// Each grow col = 44

	if m.computedWidths[0] != 10 {
		t.Errorf("fixed column: expected width 10, got %d", m.computedWidths[0])
	}
	if m.computedWidths[1] != 44 {
		t.Errorf("grow1 column: expected width 44, got %d", m.computedWidths[1])
	}
	if m.computedWidths[2] != 44 {
		t.Errorf("grow2 column: expected width 44, got %d", m.computedWidths[2])
	}
}

func TestHiddenColumn(t *testing.T) {
	cols := []Column{
		{Title: "Visible", Width: 10},
		{Title: "Hidden", Width: 10, Hidden: true},
		{Title: "Grow", Grow: true},
	}

	m := New(cols)
	m.SetSize(100, 20)

	// Hidden column should have 0 computed width
	if m.computedWidths[1] != 0 {
		t.Errorf("hidden column: expected width 0, got %d", m.computedWidths[1])
	}
}

func TestSelectedRow(t *testing.T) {
	cols := []Column{
		{Title: "ID", Width: 5},
	}

	m := New(cols)
	m.SetSize(80, 20)

	// Empty table
	if m.SelectedRow() != nil {
		t.Errorf("empty table: expected nil SelectedRow")
	}

	rows := []Row{
		{ID: "1", Cells: []string{"1"}, Data: "data1"},
		{ID: "2", Cells: []string{"2"}, Data: "data2"},
	}
	m.SetRows(rows)

	selected := m.SelectedRow()
	if selected == nil {
		t.Fatal("expected non-nil SelectedRow")
	}
	if selected.ID != "1" {
		t.Errorf("expected ID '1', got '%s'", selected.ID)
	}
	if selected.Data != "data1" {
		t.Errorf("expected Data 'data1', got '%v'", selected.Data)
	}

	m.NextRow()
	selected = m.SelectedRow()
	if selected.ID != "2" {
		t.Errorf("after NextRow: expected ID '2', got '%s'", selected.ID)
	}
}

func TestScrolling(t *testing.T) {
	cols := []Column{
		{Title: "ID", Width: 5},
	}

	m := New(cols)
	m.SetSize(80, 7) // 7 height - 2 header = 5 visible rows

	rows := make([]Row, 10)
	for i := 0; i < 10; i++ {
		rows[i] = Row{ID: string(rune('0' + i)), Cells: []string{string(rune('0' + i))}}
	}
	m.SetRows(rows)

	// Move to visible item (no scroll)
	for i := 0; i < 4; i++ {
		m.NextRow()
	}
	if m.topIndex != 0 {
		t.Errorf("at row 4: expected topIndex 0, got %d", m.topIndex)
	}

	// Move beyond visible (should scroll)
	m.NextRow()
	if m.topIndex != 1 {
		t.Errorf("at row 5: expected topIndex 1, got %d", m.topIndex)
	}
}

func TestPageNavigation(t *testing.T) {
	cols := []Column{
		{Title: "ID", Width: 5},
	}

	m := New(cols)
	m.SetSize(80, 7) // 5 visible rows

	rows := make([]Row, 20)
	for i := 0; i < 20; i++ {
		rows[i] = Row{ID: string(rune(i)), Cells: []string{}}
	}
	m.SetRows(rows)

	m.PageDown()
	if m.SelectedIndex() != 5 {
		t.Errorf("after PageDown: expected 5, got %d", m.SelectedIndex())
	}

	m.PageUp()
	if m.SelectedIndex() != 0 {
		t.Errorf("after PageUp: expected 0, got %d", m.SelectedIndex())
	}
}
