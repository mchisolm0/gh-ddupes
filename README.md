# gh-ddupes

`gh-ddupes` is a GitHub CLI extension for finding duplicate issues in large repositories. It combines a persistent cache, a keyword search index, and optional semantic search to surface likely duplicates without blocking the TUI on every startup.

## Development

Build:

```bash
go build -o gh-ddupes .
```

Run tests:

```bash
go test ./...
```

Install as a local GitHub CLI extension:

```bash
./build.zsh
```

## Runtime behavior

- Uses the current git repository to resolve the GitHub owner/repo.
- Loads cached issues immediately when available.
- Rebuilds or refreshes issue data in the background.
- Stores cache and index data under `~/.cache/gh-ddupes/<owner>-<repo>/`.
- Supports optional semantic search with Ollama or OpenAI embeddings.

## Architecture

The codebase is split into clear layers:

- `main.go`: minimal entrypoint.
- `internal/cli`: flag parsing and CLI usage text.
- `internal/bootstrap`: application wiring and program startup.
- `internal/domain`: shared domain types.
- `internal/app`: orchestration, workflows, events, and ports.
- `internal/adapters`: GitHub, cache, keyword search, and semantic search implementations.
- `internal/tui`: Bubble Tea model, state, commands, key handling, and views.
- `internal/eval`: evaluation helpers and fixture generation.

## TUI flow

- Startup loads cached issues or begins indexing.
- Issue list view lets you browse, filter, and jump by issue number.
- Duplicate view shows the selected source issue alongside candidate duplicates.
- Background indexing, refresh, and semantic embedding progress all surface in the status bar.

## Notes

- Cache compatibility is intentionally versioned. This refactor bumps the cache version, so the first run after upgrading may rebuild local cache/index data.
- Debug logs are written to `/tmp/gh-dupes.log`.
