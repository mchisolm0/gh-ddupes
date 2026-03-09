package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mchisolm0/gh-ddupes/internal/domain"
	"github.com/mchisolm0/gh-ddupes/internal/eval"
)

func main() {
	var owner string
	var repoName string
	var outputPath string
	var sampleSize int
	var seed int64
	var searchFirst int

	flag.StringVar(&owner, "owner", "", "GitHub repository owner")
	flag.StringVar(&repoName, "repo", "", "GitHub repository name")
	flag.StringVar(&outputPath, "out", "", "Output fixture path")
	flag.IntVar(&sampleSize, "sample", 12, "Number of ranking cases to include")
	flag.Int64Var(&seed, "seed", 1, "Deterministic seed for fixture curation")
	flag.IntVar(&searchFirst, "search-first", 100, "Number of closed duplicate issues to search before curating")
	flag.Parse()

	if owner == "" || repoName == "" {
		fmt.Fprintln(os.Stderr, "Usage: build_ranking_fixture -owner <owner> -repo <repo> [-out path] [-sample 12] [-seed 1] [-search-first 100]")
		os.Exit(1)
	}

	if outputPath == "" {
		outputPath = filepath.Join("testdata", "ranking", fmt.Sprintf("%s-%s.json", owner, repoName))
	}

	client, err := eval.NewGitHubDuplicateSearchClient()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating GitHub client: %v\n", err)
		os.Exit(1)
	}

	builder := eval.NewRankingFixtureBuilder(client)
	fixture, err := builder.Build(context.Background(), domain.RepoRef{
		Owner: owner,
		Name:  repoName,
	}, eval.BuildRankingFixtureOptions{
		SampleSize:  sampleSize,
		Seed:        seed,
		SearchFirst: searchFirst,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error building ranking fixture: %v\n", err)
		os.Exit(1)
	}

	if err := eval.SaveRankingFixture(outputPath, fixture); err != nil {
		fmt.Fprintf(os.Stderr, "Error saving ranking fixture: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Wrote %d issues and %d ranking cases to %s\n", len(fixture.Issues), len(fixture.Cases), outputPath)
}
