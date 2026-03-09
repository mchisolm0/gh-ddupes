package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func LoadPairsFixture(path string) ([]DuplicatePair, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading fixture: %w", err)
	}

	var pairs []DuplicatePair
	if err := json.Unmarshal(data, &pairs); err != nil {
		return nil, fmt.Errorf("parsing fixture: %w", err)
	}
	return pairs, nil
}

func SavePairsFixture(path string, pairs []DuplicatePair) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("creating fixture directory: %w", err)
	}

	data, err := json.MarshalIndent(pairs, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding fixture: %w", err)
	}

	if err := os.WriteFile(path, append(data, '\n'), 0644); err != nil {
		return fmt.Errorf("writing fixture: %w", err)
	}
	return nil
}
