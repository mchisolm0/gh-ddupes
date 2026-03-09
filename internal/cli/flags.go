package cli

import (
	"flag"
	"fmt"
	"io"

	"github.com/mchisolm0/gh-ddupes/internal/app"
)

const Version = "0.1.0"

type Config struct {
	ShowVersion bool
	Options     app.Options
}

func Parse(args []string, stderr io.Writer) (Config, error) {
	var cfg Config

	fs := flag.NewFlagSet("gh-ddupes", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&cfg.Options.NoCache, "no-cache", false, "Ignore existing cache and rebuild from scratch")
	fs.BoolVar(&cfg.Options.Refresh, "refresh", false, "Refresh open issues on startup")
	fs.BoolVar(&cfg.Options.FullRefresh, "full-refresh", false, "Full refresh of all issues on startup")
	fs.BoolVar(&cfg.ShowVersion, "version", false, "Show version information")
	fs.BoolVar(&cfg.Options.SemanticSearch, "semantic", false, "Enable semantic search (requires Ollama or OpenAI API key)")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "gh-ddupes - Find duplicate GitHub issues\n\n")
		fmt.Fprintf(stderr, "Usage: gh ddupes [flags]\n\n")
		fmt.Fprintf(stderr, "Flags:\n")
		fs.PrintDefaults()
		fmt.Fprintf(stderr, "\nSemantic Search:\n")
		fmt.Fprintf(stderr, "  --semantic uses AI embeddings for better duplicate detection.\n")
		fmt.Fprintf(stderr, "  Providers (checked in order):\n")
		fmt.Fprintf(stderr, "    1. Ollama (local, free) - install from https://ollama.ai\n")
		fmt.Fprintf(stderr, "    2. OpenAI API - set OPENAI_API_KEY environment variable\n")
		fmt.Fprintf(stderr, "\nKeybindings:\n")
		fmt.Fprintf(stderr, "  ?          Show help\n")
		fmt.Fprintf(stderr, "  Enter      Find duplicates for selected issue\n")
		fmt.Fprintf(stderr, "  Tab        Cycle filter (all/open/closed)\n")
		fmt.Fprintf(stderr, "  r          Refresh open issues\n")
		fmt.Fprintf(stderr, "  R          Full refresh\n")
		fmt.Fprintf(stderr, "  q          Quit\n")
	}

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	return cfg, nil
}
