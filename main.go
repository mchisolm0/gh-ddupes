package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

// CLI flags
var (
	noCache        bool
	refresh        bool
	fullRefresh    bool
	showVersion    bool
	semanticSearch bool
)

const version = "0.1.0"

func init() {
	flag.BoolVar(&noCache, "no-cache", false, "Ignore existing cache and rebuild from scratch")
	flag.BoolVar(&refresh, "refresh", false, "Refresh open issues on startup")
	flag.BoolVar(&fullRefresh, "full-refresh", false, "Full refresh of all issues on startup")
	flag.BoolVar(&showVersion, "version", false, "Show version information")
	flag.BoolVar(&semanticSearch, "semantic", false, "Enable semantic search (requires Ollama or OpenAI API key)")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "gh-ddupes - Find duplicate GitHub issues\n\n")
		fmt.Fprintf(os.Stderr, "Usage: gh ddupes [flags]\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nSemantic Search:\n")
		fmt.Fprintf(os.Stderr, "  --semantic uses AI embeddings for better duplicate detection.\n")
		fmt.Fprintf(os.Stderr, "  Providers (checked in order):\n")
		fmt.Fprintf(os.Stderr, "    1. Ollama (local, free) - install from https://ollama.ai\n")
		fmt.Fprintf(os.Stderr, "    2. OpenAI API - set OPENAI_API_KEY environment variable\n")
		fmt.Fprintf(os.Stderr, "\nKeybindings:\n")
		fmt.Fprintf(os.Stderr, "  ?          Show help\n")
		fmt.Fprintf(os.Stderr, "  Enter      Find duplicates for selected issue\n")
		fmt.Fprintf(os.Stderr, "  Tab        Cycle filter (all/open/closed)\n")
		fmt.Fprintf(os.Stderr, "  r          Refresh open issues\n")
		fmt.Fprintf(os.Stderr, "  R          Full refresh\n")
		fmt.Fprintf(os.Stderr, "  q          Quit\n")
	}
}

func main() {
	flag.Parse()

	if showVersion {
		fmt.Printf("gh-ddupes version %s\n", version)
		os.Exit(0)
	}

	// Create model with CLI options
	m, err := NewModelWithOptions(ModelOptions{
		NoCache:        noCache,
		Refresh:        refresh,
		FullRefresh:    fullRefresh,
		SemanticSearch: semanticSearch,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	defer m.Close() // Ensure cleanup of BoltDB and other resources

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
