package bootstrap

import (
	"fmt"
	"log"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cli/go-gh/v2/pkg/repository"
	"github.com/mchisolm0/gh-ddupes/internal/adapters/cache"
	ghadapter "github.com/mchisolm0/gh-ddupes/internal/adapters/github"
	"github.com/mchisolm0/gh-ddupes/internal/adapters/search/keyword"
	"github.com/mchisolm0/gh-ddupes/internal/adapters/search/semantic"
	"github.com/mchisolm0/gh-ddupes/internal/app"
	"github.com/mchisolm0/gh-ddupes/internal/cli"
	"github.com/mchisolm0/gh-ddupes/internal/domain"
	"github.com/mchisolm0/gh-ddupes/internal/tui"
)

func Run(args []string) int {
	cfg, err := cli.Parse(args, os.Stderr)
	if err != nil {
		return 2
	}

	if cfg.ShowVersion {
		fmt.Printf("gh-ddupes version %s\n", cli.Version)
		return 0
	}

	setupLogging()

	repoInfo, err := repository.Current()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: not in a git repo: %v\n", err)
		return 1
	}

	repo := domain.RepoRef{
		Owner: repoInfo.Owner,
		Name:  repoInfo.Name,
	}

	store, err := cache.NewStore(repo.Owner, repo.Name)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	source, err := ghadapter.NewGitHubClient()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	keywordIndex, err := keyword.NewIndex(repo.Owner, repo.Name, store.IndexPath())
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	var semanticIndex app.SemanticIndex
	if cfg.Options.SemanticSearch {
		config := semantic.GetSemanticConfig(true)
		index, semanticErr := semantic.NewIndex(store.Path(), config)
		if semanticErr == nil && index != nil {
			semanticIndex = index
		}
	}

	service := app.NewService(repo, cfg.Options, source, source, store, keywordIndex, semanticIndex)

	model, err := tui.NewModel(service, repo, cfg.Options)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	defer model.Close()

	program := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}

	return 0
}

func setupLogging() {
	logFile, err := os.OpenFile("/tmp/gh-dupes.log", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return
	}
	log.SetOutput(logFile)
}
