# AGENTS.md - Development Guidelines for gh-ddupes

This file contains guidelines for agentic coding agents working on the gh-ddupes project.

## Project Overview

gh-ddupes is a GitHub CLI extension that finds duplicate issues using full-text search. It's built with:
- Go 1.23+ 
- BubbleTea for TUI
- Bleve for search indexing
- GitHub GraphQL API
- Persistent caching

## Build & Development Commands

### Building
```bash
# Build for local development
go build -o gh-ddupes .

# Build for GitHub extension installation
./build.zsh  # Installs to ~/.local/share/gh/extensions/gh-ddupes/
```

### Testing
```bash
# Run all tests
go test ./...

# Run tests with coverage
go test -cover ./...

# Run specific test (add as needed)
go test -run TestSpecificFunction ./path/to/package
```

### Linting & Formatting
```bash
# Format code (use gofmt standard)
gofmt -w -s .

# Run go vet for static analysis
go vet ./...

# Check for unused dependencies
go mod tidy
```

### Module Management
```bash
# Add dependency
go get github.com/example/package

# Update dependencies
go get -u ./...

# Tidy module file
go mod tidy
```

## Code Style Guidelines

### Import Organization
```go
package main

import (
    // Standard library
    "fmt"
    "os"
    "time"
    
    // External dependencies
    "github.com/blevesearch/bleve/v2"
    "github.com/charmbracelet/bubbletea"
    "github.com/cli/go-gh/v2/pkg/api"
)
```

### Naming Conventions
- **Packages**: `main` only (single binary)
- **Constants**: `CamelCase` with public, `camelCase` for private
- **Variables**: `camelCase` 
- **Functions**: `CamelCase` for exported, `camelCase` for private
- **Structs**: `CamelCase` (e.g., `GitHubIssue`, `CacheMetadata`)
- **Interfaces**: `CamelCase` with `-er` suffix (e.g., `Indexer`, `Client`)
- **File names**: `lowercase.go` (e.g., `github.go`, `cache.go`)

### Error Handling Pattern
```go
// Always check errors
result, err := someFunction()
if err != nil {
    return nil, fmt.Errorf("descriptive context: %w", err)
}

// For background operations, send error messages
if err != nil {
    return m, tea.Batch(
        m.showStatusMessage("Operation failed"),
        func() tea.Msg { return indexErrorMsg{Err: err} },
    )
}
```

### Struct Definition Pattern
```go
type ExampleStruct struct {
    // Public fields (exported)
    Field1 string `json:"field1"`
    Count   int    `json:"count"`
    
    // Private fields (unexported)
    internalState bool
    cache         *CacheManager
}
```

### Function Documentation
```go
// NewExampleStruct creates a new ExampleStruct with the given parameters.
// It initializes the cache and sets up default values.
func NewExampleStruct(param1 string, param2 int) (*ExampleStruct, error) {
    // Implementation...
}
```

## Architecture Patterns

### Message-Based Updates (BubbleTea)
```go
type (
    // Progress messages
    progressMsg struct {
        Current int
        Total   int
    }
    
    // Completion messages  
    completionMsg struct {
        Result interface{}
        Err    error
    }
    
    // Status messages
    statusMsg struct {
        Message string
    }
)
```

### Background Operations
- Use channels for progress updates
- Never block the UI thread
- Send progress messages periodically
- Handle cancellation gracefully

### Cache Management
- Cache directory: `~/.cache/gh-ddupes/owner-repo/`
- Always check cache staleness on startup
- Use `CacheVersion` for schema invalidation
- Save metadata with timestamps

## File Structure

```
gh-ddupes/
├── main.go          # Entry point (minimal)
├── types.go         # All types, constants, messages
├── github.go        # GraphQL client and API calls
├── cache.go         # Cache management functions
├── indexer.go       # Bleve search index management
├── ui.go           # BubbleTea TUI implementation
├── build.zsh       # Build script
├── go.mod          # Go module file
└── PLAN.md         # Implementation plan
```

## UI Development Guidelines

### Screen Management
```go
type screen int

const (
    loadingScreen screen = iota
    selectIssueScreen
    showDuplicatesScreen
    helpScreen
)
```

### Component Initialization
```go
// Initialize lists with proper sizing
list := list.New(items, delegate, width, height-5)
list.Title = "Descriptive Title"
list.SetStatusBarItemName("item", "items")
```

### Status Bar Updates
- Always show current operation state
- Display progress for background operations
- Show keybinding hints
- Include last refresh time

## API Integration Guidelines

### GraphQL Usage
- Use the `github.com/cli/go-gh/v2/pkg/api` package
- Fetch issues, labels, and comments in single requests
- Implement rate limit handling with exponential backoff
- Cache responses to minimize API calls

### Rate Limit Handling
```go
const (
    maxRetries        = 5
    initialBackoff    = 5 * time.Second
    maxBackoff        = 2 * time.Minute
    backoffMultiplier = 2.0
)
```

## Testing Guidelines

### Unit Tests
- Test public functions extensively
- Mock external dependencies (GitHub API, file system)
- Test error paths and edge cases
- Use table-driven tests for multiple scenarios

### Integration Tests
- Test cache operations with real files
- Test Bleve indexing with sample data
- Test UI interactions with BubbleTea programs

## Performance Considerations

### Large Repository Support
- Stream issues to cache (don't hold all in memory)
- Show UI immediately with partial data
- Use background indexing with progress updates
- Implement pagination for large lists

### Memory Management
- Close file handles and database connections
- Use streaming for large data operations
- Limit concurrent goroutines

## Security Guidelines

### Credential Handling
- Use `go-gh` library for authentication (never handle tokens directly)
- Respect GitHub rate limits
- Don't log sensitive information

### File Operations
- Validate file paths before operations
- Use proper permissions for cache files
- Clean up temporary files

## Debugging

### Logging
- Debug logging goes to `/tmp/gh-dupes.log`
- Use structured logging with context
- Don't log sensitive data

### Common Issues
- Cache corruption: Delete cache directory and rebuild
- Rate limiting: Wait and retry with exponential backoff
- Index errors: Rebuild index from cache

## Key Dependencies

- `github.com/charmbracelet/bubbletea`: TUI framework
- `github.com/blevesearch/bleve/v2`: Full-text search
- `github.com/cli/go-gh/v2`: GitHub CLI integration
- `github.com/charmbracelet/bubbles`: UI components

## Release Process

Releases are automated via GitHub Actions when tags are pushed. The build process:
1. Compiles for multiple platforms
2. Creates GitHub extension artifacts
3. Generates security attestations

## Contributing

When making changes:
1. Follow the existing code patterns
2. Add tests for new functionality
3. Update documentation as needed
4. Test with repositories of different sizes
5. Verify background operations don't block UI
