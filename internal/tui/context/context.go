// Package context provides shared state and configuration for TUI components.
package context

import (
	"github.com/mchisolm0/gh-ddupes/internal/tui/theme"
)

// Layout constants for consistent sizing across components.
const (
	HeaderHeight      = 3
	FooterHeight      = 1
	TabsHeight        = 0 // Reserved for future use
	MinSidebarWidth   = 40
	DefaultSidebarPct = 40 // Sidebar takes 40% of width when open
	MinContentHeight  = 10
	MinContentWidth   = 60
)

// ProgramContext holds shared state that all components need access to.
// It is passed to components and updated on window resize or state changes.
type ProgramContext struct {
	// Screen dimensions (full terminal size)
	ScreenWidth  int
	ScreenHeight int

	// Main content area dimensions (after header/footer)
	MainContentWidth  int
	MainContentHeight int

	// Sidebar state
	SidebarOpen  bool
	SidebarWidth int

	// Theme and styles
	Theme  theme.Theme
	Styles *Styles

	// Repository info
	Owner string
	Repo  string
}

// New creates a new ProgramContext with default values.
func New(owner, repo string) *ProgramContext {
	t := theme.DefaultTheme()
	ctx := &ProgramContext{
		Theme:       t,
		SidebarOpen: true,
		Owner:       owner,
		Repo:        repo,
	}
	ctx.Styles = NewStyles(t)
	return ctx
}

// SetSize updates the screen dimensions and recalculates content area.
func (ctx *ProgramContext) SetSize(width, height int) {
	ctx.ScreenWidth = width
	ctx.ScreenHeight = height
	ctx.recalculateDimensions()
}

// ToggleSidebar toggles the sidebar open/closed state.
func (ctx *ProgramContext) ToggleSidebar() {
	ctx.SidebarOpen = !ctx.SidebarOpen
	ctx.recalculateDimensions()
}

// SetSidebarOpen sets the sidebar state explicitly.
func (ctx *ProgramContext) SetSidebarOpen(open bool) {
	ctx.SidebarOpen = open
	ctx.recalculateDimensions()
}

// recalculateDimensions updates MainContentWidth and MainContentHeight
// based on current screen size and sidebar state.
func (ctx *ProgramContext) recalculateDimensions() {
	// Calculate main content height (screen minus header and footer)
	ctx.MainContentHeight = ctx.ScreenHeight - HeaderHeight - FooterHeight
	if ctx.MainContentHeight < MinContentHeight {
		ctx.MainContentHeight = MinContentHeight
	}

	// Calculate sidebar width if open
	if ctx.SidebarOpen {
		ctx.SidebarWidth = ctx.ScreenWidth * DefaultSidebarPct / 100
		if ctx.SidebarWidth < MinSidebarWidth {
			ctx.SidebarWidth = MinSidebarWidth
		}
		// Ensure main content still has minimum width
		if ctx.ScreenWidth-ctx.SidebarWidth < MinContentWidth {
			ctx.SidebarWidth = ctx.ScreenWidth - MinContentWidth
		}
	} else {
		ctx.SidebarWidth = 0
	}

	// Main content width is screen width minus sidebar
	ctx.MainContentWidth = ctx.ScreenWidth - ctx.SidebarWidth
	if ctx.MainContentWidth < MinContentWidth {
		ctx.MainContentWidth = MinContentWidth
	}
}

// ContentWidth returns the width available for the main content area,
// accounting for borders and padding.
func (ctx *ProgramContext) ContentWidth() int {
	return ctx.MainContentWidth - 2 // Account for border
}

// ContentHeight returns the height available for the main content area,
// accounting for borders and any header within the content.
func (ctx *ProgramContext) ContentHeight() int {
	return ctx.MainContentHeight - 2 // Account for border
}

// SidebarContentWidth returns the width available inside the sidebar,
// accounting for borders and padding.
func (ctx *ProgramContext) SidebarContentWidth() int {
	if !ctx.SidebarOpen {
		return 0
	}
	return ctx.SidebarWidth - 4 // Border (2) + padding (2)
}
