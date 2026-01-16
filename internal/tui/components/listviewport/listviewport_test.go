package listviewport

import (
	"testing"

	"github.com/mchisolm0/gh-ddupes/internal/tui/context"
)

// testItem implements the Item interface for testing
type testItem struct {
	id   int
	text string
}

func (t testItem) Render(width int, selected bool, ctx *context.ProgramContext) string {
	prefix := "  "
	if selected {
		prefix = "> "
	}
	return prefix + t.text
}

func TestNew(t *testing.T) {
	m := New(80, 20, 1)

	if m.width != 80 {
		t.Errorf("expected width 80, got %d", m.width)
	}
	if m.height != 20 {
		t.Errorf("expected height 20, got %d", m.height)
	}
	if m.itemHeight != 1 {
		t.Errorf("expected itemHeight 1, got %d", m.itemHeight)
	}
	if m.visibleCount != 20 {
		t.Errorf("expected visibleCount 20, got %d", m.visibleCount)
	}
}

func TestSetItems(t *testing.T) {
	m := New(80, 20, 1)

	items := []Item{
		testItem{1, "Item 1"},
		testItem{2, "Item 2"},
		testItem{3, "Item 3"},
	}

	m.SetItems(items)

	if m.ItemCount() != 3 {
		t.Errorf("expected 3 items, got %d", m.ItemCount())
	}
	if m.CurrIndex() != 0 {
		t.Errorf("expected currIndex 0, got %d", m.CurrIndex())
	}
}

func TestNavigation(t *testing.T) {
	m := New(80, 5, 1)

	items := make([]Item, 10)
	for i := 0; i < 10; i++ {
		items[i] = testItem{i, "Item"}
	}
	m.SetItems(items)

	// Test NextItem
	m.NextItem()
	if m.CurrIndex() != 1 {
		t.Errorf("after NextItem: expected currIndex 1, got %d", m.CurrIndex())
	}

	// Test PrevItem
	m.PrevItem()
	if m.CurrIndex() != 0 {
		t.Errorf("after PrevItem: expected currIndex 0, got %d", m.CurrIndex())
	}

	// Test PrevItem at start (should stay at 0)
	m.PrevItem()
	if m.CurrIndex() != 0 {
		t.Errorf("PrevItem at start: expected currIndex 0, got %d", m.CurrIndex())
	}

	// Test GoToBottom
	m.GoToBottom()
	if m.CurrIndex() != 9 {
		t.Errorf("after GoToBottom: expected currIndex 9, got %d", m.CurrIndex())
	}

	// Test NextItem at end (should stay at 9)
	m.NextItem()
	if m.CurrIndex() != 9 {
		t.Errorf("NextItem at end: expected currIndex 9, got %d", m.CurrIndex())
	}

	// Test GoToTop
	m.GoToTop()
	if m.CurrIndex() != 0 {
		t.Errorf("after GoToTop: expected currIndex 0, got %d", m.CurrIndex())
	}
}

func TestScrolling(t *testing.T) {
	m := New(80, 5, 1) // 5 visible items

	items := make([]Item, 10)
	for i := 0; i < 10; i++ {
		items[i] = testItem{i, "Item"}
	}
	m.SetItems(items)

	// Initial state: top=0, bottom=4
	if m.topIndex != 0 {
		t.Errorf("initial: expected topIndex 0, got %d", m.topIndex)
	}

	// Move to item 4 (last visible without scroll)
	for i := 0; i < 4; i++ {
		m.NextItem()
	}
	if m.topIndex != 0 {
		t.Errorf("at item 4: expected topIndex 0, got %d", m.topIndex)
	}

	// Move to item 5 (should scroll)
	m.NextItem()
	if m.currIndex != 5 {
		t.Errorf("expected currIndex 5, got %d", m.currIndex)
	}
	if m.topIndex != 1 {
		t.Errorf("at item 5: expected topIndex 1, got %d", m.topIndex)
	}

	// Scroll back up
	for i := 0; i < 5; i++ {
		m.PrevItem()
	}
	if m.currIndex != 0 {
		t.Errorf("expected currIndex 0, got %d", m.currIndex)
	}
	if m.topIndex != 0 {
		t.Errorf("back at top: expected topIndex 0, got %d", m.topIndex)
	}
}

func TestPageNavigation(t *testing.T) {
	m := New(80, 5, 1) // 5 visible items

	items := make([]Item, 20)
	for i := 0; i < 20; i++ {
		items[i] = testItem{i, "Item"}
	}
	m.SetItems(items)

	// PageDown should move by visibleCount
	m.PageDown()
	if m.CurrIndex() != 5 {
		t.Errorf("after PageDown: expected currIndex 5, got %d", m.CurrIndex())
	}

	// PageUp should move back
	m.PageUp()
	if m.CurrIndex() != 0 {
		t.Errorf("after PageUp: expected currIndex 0, got %d", m.CurrIndex())
	}

	// Go to end and PageDown (should stay at end)
	m.GoToBottom()
	m.PageDown()
	if m.CurrIndex() != 19 {
		t.Errorf("PageDown at end: expected currIndex 19, got %d", m.CurrIndex())
	}
}

func TestEmptyList(t *testing.T) {
	m := New(80, 20, 1)

	// Operations on empty list should not panic
	m.NextItem()
	m.PrevItem()
	m.GoToTop()
	m.GoToBottom()
	m.PageDown()
	m.PageUp()

	if m.CurrIndex() != 0 {
		t.Errorf("empty list: expected currIndex 0, got %d", m.CurrIndex())
	}
	if m.SelectedItem() != nil {
		t.Errorf("empty list: expected nil SelectedItem")
	}
}

func TestScrollPercent(t *testing.T) {
	m := New(80, 5, 1) // 5 visible items

	items := make([]Item, 10)
	for i := 0; i < 10; i++ {
		items[i] = testItem{i, "Item"}
	}
	m.SetItems(items)

	// At top, scroll percent should be 0
	if m.ScrollPercent() != 0 {
		t.Errorf("at top: expected scroll percent 0, got %d", m.ScrollPercent())
	}

	// At bottom
	m.GoToBottom()
	if m.ScrollPercent() != 100 {
		t.Errorf("at bottom: expected scroll percent 100, got %d", m.ScrollPercent())
	}
}

func TestSetSize(t *testing.T) {
	m := New(80, 20, 1)

	items := make([]Item, 10)
	for i := 0; i < 10; i++ {
		items[i] = testItem{i, "Item"}
	}
	m.SetItems(items)

	// Select item 5
	for i := 0; i < 5; i++ {
		m.NextItem()
	}

	// Resize to smaller
	m.SetSize(80, 3)

	if m.visibleCount != 3 {
		t.Errorf("after resize: expected visibleCount 3, got %d", m.visibleCount)
	}

	// Selection should still be visible
	if m.CurrIndex() != 5 {
		t.Errorf("after resize: expected currIndex 5, got %d", m.CurrIndex())
	}
	if m.currIndex < m.topIndex || m.currIndex > m.bottomIndex {
		t.Errorf("after resize: selection not visible (curr=%d, top=%d, bottom=%d)",
			m.currIndex, m.topIndex, m.bottomIndex)
	}
}
