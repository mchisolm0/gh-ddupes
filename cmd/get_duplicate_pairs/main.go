package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	ghadapter "github.com/mchisolm0/gh-ddupes/internal/adapters/github"
	"github.com/mchisolm0/gh-ddupes/internal/domain"
	"github.com/mchisolm0/gh-ddupes/internal/eval"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintf(os.Stderr, "Usage: %s <owner> <repo> [sample_size] [scan_limit]\n", os.Args[0])
		os.Exit(1)
	}

	repo := domain.RepoRef{
		Owner: os.Args[1],
		Name:  os.Args[2],
	}

	sampleSize := 25
	if len(os.Args) >= 4 {
		if value, err := strconv.Atoi(os.Args[3]); err == nil && value > 0 {
			sampleSize = value
		}
	}

	scanLimit := 1000
	if len(os.Args) >= 5 {
		if value, err := strconv.Atoi(os.Args[4]); err == nil && value > 0 {
			scanLimit = value
		}
	}

	client, err := ghadapter.NewGitHubClient()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error creating GitHub client: %v\n", err)
		os.Exit(1)
	}

	miner := eval.NewPairMiner(client)
	pairs, err := miner.Mine(context.Background(), repo, scanLimit)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error mining duplicate pairs: %v\n", err)
		os.Exit(1)
	}

	sample := eval.SamplePairs(pairs, sampleSize, 0)
	output, err := json.MarshalIndent(sample, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding JSON: %v\n", err)
		os.Exit(1)
	}

	fmt.Println(string(output))
}
