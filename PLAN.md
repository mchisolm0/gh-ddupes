# gh-ddupes Implementation Plan

## Status: ✅ PHASES 1-4 COMPLETED

The following phases have been implemented:
- **Phase 1**: Refactor & Prepare ✅
- **Phase 2**: GraphQL API Migration ✅
- **Phase 3**: Intelligent Caching ✅
- **Phase 4**: Progressive Indexing ✅

Remaining:
- Phase 5: Refresh & Keybindings (Mostly Complete)
- Phase 6: Polish


## Overview

This plan covers three major improvements:
1. **GraphQL API Migration** - Replace REST with GraphQL for efficient data fetching
2. **Progressive/Background Indexing** - Show UI immediately while indexing continues
3. **Intelligent Caching** - Cache GraphQL data, auto-refresh daily, manual refresh option

---

## Current State Analysis

The app currently:
- **Blocks completely** while building the Bleve index on first run
- Uses the **REST API** which requires:
  - One request per page of issues (100 max per page)
  - **Separate requests for each issue's comments** (the biggest bottleneck!)
- Only shows the UI after the entire index is built
- Stores index in temp directory (lost on reboot)

For a repo with 3,000+ open issues where many have comments, that's 30+ pages of issues + hundreds of comment requests = **hundreds of API calls** before the user sees anything.

---

## Part 1: GraphQL API Migration

### Goal
Replace REST API with GraphQL to:
- Fetch issues + comments + labels in **one request per page**
- Get `totalCount` upfront for accurate progress
- Reduce API calls by ~95% for comment-heavy repos

### 1.1 GraphQL Query Design

```graphql
query FetchIssues($owner: String!, $name: String!, $cursor: String) {
  repository(owner: $owner, name: $name) {
    issues(first: 100, after: $cursor, orderBy: {field: CREATED_AT, direction: DESC}) {
      totalCount
      pageInfo {
        hasNextPage
        endCursor
      }
      nodes {
        number
        title
        body
        state
        labels(first: 20) {
          nodes { name }
        }
        comments(first: 50) {
          totalCount
          nodes { body }
        }
      }
    }
  }
}
```

**Key advantages:**
- `totalCount` gives us the total immediately for progress bars
- Issues, labels, AND comments all in one response
- Cursor-based pagination is more reliable than page numbers
- GraphQL rate limit is points-based (this query ≈ 1 point)

### 1.2 Go Structs for Response

```go
// GraphQL response types
type GQLResponse struct {
    Repository struct {
        Issues struct {
            TotalCount int
            PageInfo   struct {
                HasNextPage bool
                EndCursor   string
            }
            Nodes []GQLIssue
        }
    }
}

type GQLIssue struct {
    Number   int
    Title    string
    Body     string
    State    string
    Labels   struct {
        Nodes []struct {
            Name string
        }
    }
    Comments struct {
        TotalCount int
        Nodes      []struct {
            Body string
        }
    }
}
```

### 1.3 GraphQL Client Setup

The `go-gh` library already includes GraphQL support:

```go
import "github.com/cli/go-gh/v2/pkg/api"

func NewGitHubClient() (*api.GraphQLClient, error) {
    return api.NewGraphQLClient(api.ClientOptions{
        Timeout: 30 * time.Second,
    })
}

func FetchIssuesPage(client *api.GraphQLClient, owner, repo, cursor string) (*GQLResponse, error) {
    var response GQLResponse
    
    variables := map[string]interface{}{
        "owner":  owner,
        "name":   repo,
        "cursor": cursor,
    }
    
    err := client.Do(issuesQuery, variables, &response)
    return &response, err
}
```

### 1.4 Implementation Steps

| Step | Description | Complexity |
|------|-------------|------------|
| 1 | Add `github.go` with GraphQL client and query | Medium |
| 2 | Create response parsing functions | Low |
| 3 | Replace REST fetching in `BuildIndex` with GraphQL | Medium |
| 4 | Remove individual comment-fetching loop | Low |
| 5 | Update error handling for GraphQL errors | Low |

---

## Part 2: Intelligent Caching

### Goal
- Cache fetched issue data to avoid re-fetching on every run
- Auto-refresh open issues daily (closed issues rarely change)
- Allow manual refresh via keybinding

### 2.1 Cache Structure

```
~/.cache/gh-ddupes/
├── owner-repo/
│   ├── metadata.json      # Last refresh times, total counts
│   ├── issues.json        # Cached issue data (or split into pages)
│   └── index.bleve/       # Bleve search index
```

### 2.2 Metadata Schema

```go
type CacheMetadata struct {
    Owner           string    `json:"owner"`
    Repo            string    `json:"repo"`
    LastFullRefresh time.Time `json:"last_full_refresh"`
    LastOpenRefresh time.Time `json:"last_open_refresh"`
    TotalIssues     int       `json:"total_issues"`
    IndexedIssues   int       `json:"indexed_issues"`
    Version         int       `json:"version"` // For cache invalidation on schema changes
}
```

### 2.3 Refresh Strategy

For repos with 3,000+ issues, **all refreshes happen in the background** while showing the UI immediately with cached/partial data.

| Scenario | Action |
|----------|--------|
| No cache exists | Show loading UI, fetch all issues in background with progress |
| Cache exists (any age) | **Show UI immediately from cache**, then check staleness |
| Cache < 24 hours old | No background refresh needed |
| Cache > 24 hours old | Start background refresh of open issues while UI is usable |
| Manual refresh (`r` key) | Start background refresh of open issues, UI remains interactive |
| Full refresh (`R` key) | Start background refresh of ALL issues, UI remains interactive |

**Key principle**: The user should NEVER wait for a refresh to complete. They can browse and search cached issues while new data loads in the background.

### 2.4 Open Issues Refresh Logic

```go
// Only fetch issues updated since last refresh
query FetchRecentIssues($owner: String!, $name: String!, $since: DateTime!) {
  repository(owner: $owner, name: $name) {
    issues(first: 100, filterBy: {states: OPEN}, orderBy: {field: UPDATED_AT, direction: DESC}) {
      nodes {
        number
        title
        body
        state
        updatedAt
        labels(first: 20) { nodes { name } }
        comments(first: 50) { nodes { body } }
      }
    }
  }
}
```

### 2.5 Cache Location

```go
func getCacheDir(owner, repo string) string {
    cacheDir, err := os.UserCacheDir()
    if err != nil {
        cacheDir = os.TempDir()
    }
    return filepath.Join(cacheDir, "gh-ddupes", fmt.Sprintf("%s-%s", owner, repo))
}
```

### 2.6 Implementation Steps

| Step | Description | Complexity |
|------|-------------|------------|
| 1 | Create `cache.go` with cache read/write functions | Medium |
| 2 | Define `CacheMetadata` struct and JSON serialization | Low |
| 3 | Add cache staleness check on startup | Low |
| 4 | Implement incremental open-issue refresh | Medium |
| 5 | Update Bleve index location to cache directory | Low |
| 6 | Add cache versioning for schema changes | Low |

---

## Part 3: Background/Progressive Indexing

### Goal
Show the TUI immediately and let users interact while indexing continues in the background.

### 3.1 New Message Types

```go
// Messages for progressive indexing
type indexProgressMsg struct {
    Indexed int
    Total   int  // -1 if unknown yet
    Done    bool
}

type initialIssuesBatchMsg struct {
    Issues []GitHubIssue
}

type indexErrorMsg struct {
    Err error
}

type refreshRequestMsg struct {
    FullRefresh bool // false = open only, true = everything
}

type refreshCompleteMsg struct {
    NewIssues     int
    UpdatedIssues int
}
```

### 3.2 Model Changes

```go
type model struct {
    // ... existing fields ...
    
    // Progressive indexing state
    indexProgress   int      // Issues indexed so far
    indexTotal      int      // Total issues (-1 if unknown)
    isIndexing      bool     // Background indexing in progress
    indexingDone    bool     // Indexing complete
    
    // Cache state
    cacheMetadata   *CacheMetadata
    lastRefresh     time.Time
    isRefreshing    bool     // Manual refresh in progress
    
    // Allow early interaction
    canSearch       bool     // Enough indexed to allow searching
}
```

### 3.3 New Indexing Flow

**Phase A: Immediate Display (Always)**
1. `Init()` starts the TUI
2. Check if cache exists:
   - **Cache exists**: Load from cache immediately → show `selectIssueScreen` within 1-2 seconds
   - **No cache**: Show loading screen with progress indicator
3. UI is interactive as soon as ANY data is available

**Phase B: Background Loading (No cache)**
1. For repos with 3,000+ issues, this is critical
2. Start goroutine that fetches all pages via GraphQL
3. After first batch (100 issues): transition to `selectIssueScreen` immediately
4. Continue fetching remaining pages in background
5. Send progress updates: "Loading: 500/3,200 issues..."
6. Index each batch as it arrives, save to cache incrementally
7. User can browse/search with partial data while loading continues

**Phase C: Background Refresh (Cache exists but stale)**
1. Load cache immediately → UI is usable
2. Start background goroutine to fetch updated open issues
3. Status bar shows: "Refreshing open issues... 150/3,200"
4. As updates arrive, merge into index and cache
5. List updates in real-time as new/changed issues are found
6. On completion: "Refresh complete: 23 new, 47 updated issues"

**Phase D: Manual Refresh (User presses `r` or `R`)**
1. UI remains fully interactive
2. Start background refresh (open-only for `r`, full for `R`)
3. Status bar shows progress
4. User can continue browsing while refresh happens
5. Show toast/notification when complete

### 3.4 Implementation Steps

| Step | Description | Complexity |
|------|-------------|------------|
| 1 | Create `indexer.go` with `BackgroundIndexer` struct | Medium |
| 2 | Add `tea.Sub` subscription for progress updates | Medium |
| 3 | Modify `BuildIndex` to be incremental/resumable | High |
| 4 | Update UI to show indexing progress in status bar | Low |
| 5 | Add "early exit" logic to show first batch fast | Medium |
| 6 | Integrate cache loading on startup | Medium |

---

## Part 4: Keybindings

### 4.1 New Keybindings

| Key | Action | Screen |
|-----|--------|--------|
| `r` | Background refresh open issues (UI stays interactive) | Any |
| `R` | Background full refresh (UI stays interactive) | Any |
| `c` | Clear cache and rebuild | Any |
| `?` | Show help/keybindings | Any |

### 4.2 Keybinding Implementation

```go
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch msg := msg.(type) {
    case tea.KeyMsg:
        switch msg.String() {
        case "r":
            if !m.isRefreshing {
                m.isRefreshing = true
                // Background refresh - UI remains interactive
                return m, tea.Batch(
                    m.refreshOpenIssues(),
                    m.showStatusMessage("Refreshing open issues in background..."),
                )
            }
        case "R":
            if !m.isRefreshing {
                m.isRefreshing = true
                // Background full refresh - UI remains interactive
                return m, tea.Batch(
                    m.fullRefresh(),
                    m.showStatusMessage("Full refresh in background..."),
                )
            }
        case "c":
            return m, m.clearCacheAndRebuild()
        case "?":
            m.showHelp = !m.showHelp
            return m, nil
        }
    }
    // ... rest of update logic
}
```

### 4.3 UI Feedback

```go
func (m model) statusBar() string {
    var parts []string
    
    // Always show refresh status if active (but UI is still usable)
    if m.isRefreshing {
        parts = append(parts, fmt.Sprintf("%s Refreshing: %d/%d", 
            m.spinner.View(), m.refreshProgress, m.refreshTotal))
    }
    if m.isIndexing {
        parts = append(parts, fmt.Sprintf("%s Loading: %d/%d issues", 
            m.spinner.View(), m.indexProgress, m.indexTotal))
    }
    
    // Show cached issue count so user knows data is available
    if m.indexedCount > 0 {
        parts = append(parts, fmt.Sprintf("%d issues indexed", m.indexedCount))
    }
    
    age := time.Since(m.lastRefresh)
    parts = append(parts, fmt.Sprintf("Updated %s ago", humanizeDuration(age)))
    parts = append(parts, "'r' refresh | '?' help")
    
    return strings.Join(parts, " | ")
}
```

---

## Part 5: File Structure After Refactor

```
gh-ddupes/
├── main.go          # Entry point, minimal
├── types.go         # GitHubIssue, DuplicateResult, messages
├── github.go        # GraphQL client, queries, response parsing
├── cache.go         # Cache management, metadata, staleness checks
├── indexer.go       # Bleve index management, background indexing
├── ui.go            # BubbleTea model, views, update logic
├── keybindings.go   # Keybinding handlers and help text
├── go.mod
├── go.sum
├── PLAN.md          # This file
└── cmd/testlist/    # (existing test code)
```

---

## Part 6: API Comparison

| Metric | REST (Current) | GraphQL (Proposed) |
|--------|---------------|-------------------|
| Issues per request | 100 | 100 |
| Comments | 1 request per issue | Included with issue |
| Total count | Not available | First response |
| Rate limit cost | 1 request = 1 point | ~1 point per query |
| **1000 issues, 200 with comments** | **210+ requests** | **10 requests** |

---

## Part 7: Implementation Phases

### Phase 1: Refactor & Prepare (No behavior change)
1. Extract types and functions into separate files:
   - `types.go` - `GitHubIssue`, `DuplicateResult`, etc.
   - `indexer.go` - `BuildIndex`, `FindDuplicates`
   - `ui.go` - All TUI-related code
   - `main.go` - Entry point only

### Phase 2: GraphQL Migration
2. Add `github.go` - GraphQL client and queries
3. Update `indexer.go` - Use GraphQL instead of REST
4. Test - Verify same functionality with faster fetching

### Phase 3: Caching
5. Add `cache.go` - Cache management functions
6. Move index to persistent cache directory
7. Implement cache loading on startup
8. Add staleness detection and metadata tracking

### Phase 4: Progressive Indexing  
9. Add subscription pattern - Use `tea.Sub` or channel-based commands
10. Split `BuildIndex` into:
    - `LoadFromCache()` - Quick cache load, returns immediately
    - `FetchFirstBatch()` - Get first 100 issues, show UI
    - `ContinueIndexing()` - Background goroutine for remaining issues
    - `BackgroundRefresh()` - Refresh while UI is interactive
11. Update UI - Show progress in status bar, keep list interactive
12. Handle race conditions - Ensure thread-safe index access
13. Real-time list updates - New issues appear as they're fetched

### Phase 5: Refresh & Keybindings
13. Implement `r` for open-issue refresh
14. Implement `R` for full refresh
15. Add status bar with refresh info
16. Add help overlay (`?`)

### Phase 6: Polish
17. Add cancellation - Stop indexing if user quits early
18. Error resilience - Retry failed pages, handle rate limits
19. Add `--no-cache` flag for debugging
20. Add `--refresh` flag for CLI-based refresh

---

## Part 8: Risk Mitigation

1. **GraphQL API differences**: Some fields may differ slightly - need to verify label/state formats
2. **Comment pagination**: GraphQL query limits comments to 50 per issue - may need secondary fetches for issues with 100+ comments (rare)
3. **Index corruption**: Background writing to Bleve needs careful synchronization (Bleve handles this internally, but batching helps)
4. **User cancellation**: Need to clean up goroutines properly on `ctrl+c`
5. **Cache corruption**: Add integrity checks, auto-rebuild on corruption
6. **Disk space**: Large repos may have significant cache size - consider compression

---

## Part 9: Time Estimates

| Phase | Estimated Time |
|-------|----------------|
| Phase 1: Refactor | 1-2 hours |
| Phase 2: GraphQL | 2-3 hours |
| Phase 3: Caching | 2-3 hours |
| Phase 4: Progressive Indexing | 4-5 hours |
| Phase 5: Refresh & Keybindings | 2-3 hours |
| Phase 6: Polish | 2-3 hours |
| **Total** | **13-19 hours** |

> **Note**: Phase 4 is larger due to the requirement that the UI must remain interactive during all background operations, which requires careful state management for repos with 3,000+ issues.

---

## Part 10: Success Criteria

- [x] First UI appears within 2 seconds of launch (with cache)
- [x] First UI appears within 5 seconds (without cache, shows first 100 issues)
- [x] **UI remains fully interactive during all background operations** - ✅ Implemented
- [x] Background indexing shows accurate progress (e.g., "Loading: 1,500/3,200 issues") - ✅ Status bar shows progress
- [x] User can browse and search while background loading continues - ✅ Implemented
- [x] Cache persists across sessions - ✅ Uses `~/.cache/gh-ddupes/`
- [x] `r` starts background refresh without blocking UI - ✅ Implemented
- [x] `R` starts full background refresh without blocking UI - ✅ Implemented
- [x] Status bar shows: refresh progress, indexed count, last update time - ✅ Implemented
- [x] 10x reduction in API calls for comment-heavy repos - ✅ GraphQL fetches all in one request
- [ ] Works smoothly for repos with 3,000+ open issues - ⚠️ Needs testing

## Part 11: Completed Implementation

### Files Created/Modified

| File | Description | Status |
|------|-------------|--------|
| `main.go` | Entry point, minimal | ✅ Complete |
| `types.go` | Shared types, messages, constants | ✅ Complete |
| `github.go` | GraphQL client and queries | ✅ Complete |
| `cache.go` | Cache management (read, write, metadata) | ✅ Complete |
| `indexer.go` | Bleve index management, background indexing | ✅ Complete |
| `ui.go` | BubbleTea TUI model with background loading | ✅ Complete |
| `PLAN.md` | This plan | ✅ Updated |

### Key Features Implemented

1. **GraphQL API**: Single request fetches issues + labels + comments
2. **Persistent Cache**: Uses `~/.cache/gh-ddupes/owner-repo/`
3. **Background Loading**: UI shows immediately with cached/partial data
4. **Status Bar**: Shows progress, refresh status, last update time
5. **Keybindings**: `r` refresh open, `R` full refresh, `c` clear cache

### Remaining Work

- [x] Real-time list updates as new issues arrive
- [x] Better error handling for rate limits (with user notifications)
- [x] CLI flags (`--no-cache`, `--refresh`, `--full-refresh`, `--version`)
- [x] Toast notifications for refresh completion (with color styling)
- [ ] Testing with large repo (3,000+ issues)

## Part 12: Large Repo Considerations (3,000+ issues)

### Performance Targets
| Operation | Target Time |
|-----------|-------------|
| Launch with cache | < 2 seconds to interactive UI |
| Launch without cache | < 5 seconds to first 100 issues displayed |
| Full index build (3,000 issues) | 2-5 minutes in background |
| Open-issue refresh | 30-60 seconds in background |
| Search/duplicate detection | < 500ms |

### Memory Management
- Stream issues to disk cache as they arrive (don't hold all in memory)
- Bleve handles index memory efficiently
- Consider pagination of issue list if >1,000 visible items

### Rate Limiting
- GraphQL: 5,000 points/hour (each query ≈ 1 point)
- 3,200 issues = 32 pages = ~32 points (well under limit)
- Add exponential backoff for rate limit errors
- Show friendly message if rate limited: "GitHub rate limit reached, will retry in X minutes"

---

## Part 13: Duplicate Detection Improvements

### Status: ✅ IMPLEMENTED

### Problem Analysis

Current duplicate detection has several issues identified through real-world testing:

**Example Case**: Issue #46476 is a confirmed duplicate of #45316, but ranks poorly.

| Issue #46476 (Duplicate) | Issue #45316 (Original) |
|--------------------------|-------------------------|
| Title: "Please, hide `<think>` with LMStudio provider" | Title: "AI: Seeing exposed `<thinking>` tags with the built-in agent" |
| Labels: `area:ai/lmstudio`, `priority:P3` | Labels: `area:ai`, `area:ai/agent thread`, `priority:P2` |
| Body: Describes `<think>` tags showing, LM Studio + Qwen model | Body: Describes `<think>`, `[THINK]`, etc. tags with various models |

**Why they should match:**
1. Both about thinking/reasoning tags being exposed in AI output
2. Both use LM Studio as backend
3. Both reference Qwen models
4. Labels are hierarchically related (`area:ai/lmstudio` → `area:ai`)

**Why current algorithm fails:**
1. **Keyword analyzer on title**: Treats entire title as single token - "Please, hide `<think>`..." won't match "AI: Seeing exposed `<thinking>`..."
2. **No label matching**: Labels are indexed but not used in duplicate search
3. **No preprocessing**: HTML tags, markdown, URLs dilute the signal
4. **No state preference**: Closed duplicates should rank higher (likely already resolved)
5. **Simple disjunction**: OR query doesn't weight field overlap properly

### Improvement Plan

#### Phase 1: Fix Text Analysis (High Impact, Low Effort)

**1.1 Change Title Analyzer**
```go
// BEFORE: keyword analyzer (entire title = 1 token)
titleField.Analyzer = "keyword"

// AFTER: standard analyzer with boost
titleField.Analyzer = "standard"
```

**1.2 Add Text Preprocessing**
```go
func preprocessText(text string) string {
    // Remove HTML tags (including <think>, <thinking>, etc.)
    text = stripHTMLTags(text)
    
    // Remove markdown image syntax ![alt](url)
    text = removeMarkdownImages(text)
    
    // Remove URLs
    text = removeURLs(text)
    
    // Remove code blocks (``` ... ```)
    text = removeCodeBlocks(text)
    
    // Normalize whitespace
    text = normalizeWhitespace(text)
    
    return text
}
```

**1.3 Extract Key Terms from Tags**
```go
// Extract meaningful terms from HTML-like tags
// "<think>" → "think"
// "<thinking>" → "thinking"  
// "[THINK]" → "think"
func extractTagTerms(text string) []string {
    patterns := []string{
        `<(\w+)>`,      // <think>
        `</(\w+)>`,     // </think>
        `\[(\w+)\]`,    // [THINK]
    }
    // Extract and return unique terms
}
```

#### Phase 2: Label Matching (High Impact, Medium Effort)

**2.1 Hierarchical Label Matching**
```go
// Labels like "area:ai/lmstudio" should match "area:ai"
func labelMatchScore(sourceLabels, targetLabels []string) float64 {
    score := 0.0
    for _, source := range sourceLabels {
        for _, target := range targetLabels {
            if source == target {
                score += 1.0  // Exact match
            } else if isHierarchicalMatch(source, target) {
                score += 0.7  // Hierarchical match
            } else if sharePrefix(source, target) {
                score += 0.3  // Same category
            }
        }
    }
    return score
}

// "area:ai/lmstudio" matches "area:ai" (child matches parent)
// "area:ai" matches "area:ai/lmstudio" (parent matches child)
func isHierarchicalMatch(a, b string) bool {
    return strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}
```

**2.2 Include Labels in Search Query**
```go
func (i *Indexer) FindDuplicates(source GitHubIssue, limit int) ([]DuplicateResult, error) {
    // ... existing title/body queries ...
    
    // Add label query
    if len(source.Labels) > 0 {
        labelText := strings.Join(source.Labels, " ")
        labelQuery := bleve.NewMatchQuery(labelText)
        labelQuery.SetField("labels")
        labelQuery.SetBoost(1.5)  // Labels are strong signal
        queries = append(queries, labelQuery)
    }
}
```

#### Phase 3: Improved Scoring (High Impact, Medium Effort)

**3.1 Multi-Factor Scoring**
```go
type DuplicateScore struct {
    TextScore    float64  // From Bleve full-text search
    LabelScore   float64  // From label matching
    StateBonus   float64  // Closed issues get bonus
    FinalScore   float64  // Combined score
}

func calculateFinalScore(textScore float64, source, candidate GitHubIssue) DuplicateScore {
    score := DuplicateScore{TextScore: textScore}
    
    // Label matching (0.0 - 1.0)
    score.LabelScore = labelMatchScore(source.Labels, candidate.Labels)
    
    // State bonus: closed issues rank higher for duplicates
    // Rationale: If looking for dupes of an open issue, closed ones 
    // are likely already resolved and are better canonical references
    if candidate.State == "CLOSED" || candidate.State == "closed" {
        score.StateBonus = 0.1  // 10% boost for closed issues
    }
    
    // Weighted combination
    score.FinalScore = (textScore * 0.6) + 
                       (score.LabelScore * 0.3) + 
                       (score.StateBonus * textScore)  // Proportional bonus
    
    return score
}
```

**3.2 Configurable Minimum Similarity Threshold**
```go
// In types.go or config
const (
    DefaultMinSimilarity = 0.3  // 30% minimum to show
)

// In Model
type Model struct {
    // ...
    minSimilarity float64  // Configurable threshold
}

// Filter results below threshold
func (i *Indexer) FindDuplicates(source GitHubIssue, limit int, minSimilarity float64) ([]DuplicateResult, error) {
    // ... search logic ...
    
    var filtered []DuplicateResult
    for _, result := range results {
        if result.NormalizedScore >= minSimilarity {
            filtered = append(filtered, result)
        }
    }
    return filtered, nil
}
```

**3.3 Score Normalization**
```go
// Normalize scores to 0-100% for display
func normalizeScore(score, maxScore float64) float64 {
    if maxScore == 0 {
        return 0
    }
    normalized := (score / maxScore) * 100
    // Cap at 100%
    if normalized > 100 {
        normalized = 100
    }
    return normalized
}
```

#### Phase 4: Query Improvements (Medium Impact, Low Effort)

**4.1 Use Boolean Query with Boosting**
```go
func buildDuplicateQuery(source GitHubIssue) query.Query {
    // Preprocess text
    titleText := preprocessText(source.Title)
    bodyText := preprocessText(source.Body)
    tagTerms := extractTagTerms(source.Title + " " + source.Body)
    
    // Title query (highest weight)
    titleQuery := bleve.NewMatchQuery(titleText)
    titleQuery.SetField("title")
    titleQuery.SetBoost(3.0)
    
    // Body query (medium weight)
    bodyQuery := bleve.NewMatchQuery(bodyText)
    bodyQuery.SetField("body")
    bodyQuery.SetBoost(1.0)
    
    // Tag terms query (boost extracted terms like "think", "thinking")
    if len(tagTerms) > 0 {
        tagQuery := bleve.NewMatchQuery(strings.Join(tagTerms, " "))
        tagQuery.SetBoost(2.0)  // High signal terms
    }
    
    // Label query
    if len(source.Labels) > 0 {
        labelQuery := bleve.NewMatchQuery(strings.Join(source.Labels, " "))
        labelQuery.SetField("labels")
        labelQuery.SetBoost(1.5)
    }
    
    // Combine with disjunction (OR) but scoring rewards multiple matches
    return bleve.NewDisjunctionQuery(titleQuery, bodyQuery, tagQuery, labelQuery)
}
```

### Implementation Order

| Priority | Task | Effort | Impact | Status |
|----------|------|--------|--------|--------|
| 1 | Change title analyzer from `keyword` to `standard` | Low | High | ✅ Done |
| 2 | Add text preprocessing (strip HTML, URLs, code blocks) | Medium | High | ✅ Done |
| 3 | Add label matching to search query | Medium | High | ✅ Done |
| 4 | Implement hierarchical label matching | Medium | Medium | ✅ Done |
| 5 | Add state bonus (closed issues rank higher) | Low | Medium | ✅ Done |
| 6 | Add configurable minimum similarity threshold | Low | Medium | Deferred |
| 7 | Extract and boost tag terms (`<think>` → "think") | Medium | Medium | ✅ Done |
| 8 | Improve score normalization and display | Low | Low | ✅ Done |

### Configuration Options

```go
// DuplicateConfig holds settings for duplicate detection
type DuplicateConfig struct {
    MinSimilarity      float64  // Minimum score to display (0.0-1.0), default 0.3
    TitleBoost         float64  // Weight for title matches, default 3.0
    BodyBoost          float64  // Weight for body matches, default 1.0
    LabelBoost         float64  // Weight for label matches, default 1.5
    ClosedStateBonus   float64  // Bonus for closed issues, default 0.1
    MaxResults         int      // Maximum results to return, default 20
}
```

### Success Criteria

- [ ] Issue #46476 ranks in top 5 when searching from #45316 (and vice versa) - Needs testing
- [x] Hierarchical labels match: `area:ai/lmstudio` matches `area:ai` - ✅ Implemented
- [x] Closed issues rank higher than open issues (equal text similarity) - ✅ Implemented (10% bonus)
- [ ] Results below minimum threshold are hidden - Deferred (configurable threshold)
- [x] Search terms like "think", "thinking" match despite different tag formats - ✅ Implemented
- [ ] Performance: duplicate search completes in <500ms for 20k issue index - Needs testing

### Testing Plan

1. **Unit Tests**
   - `TestHierarchicalLabelMatch`: Verify `area:ai/lmstudio` matches `area:ai`
   - `TestPreprocessText`: Verify HTML, URLs, code blocks are stripped
   - `TestExtractTagTerms`: Verify `<think>` → "think"
   - `TestStateBonus`: Verify closed issues get score boost

2. **Integration Tests**
   - Use known duplicate pairs from real repos
   - Verify ranking improvements with before/after comparison

3. **Manual Testing**
   - Test with zed-industries/zed issues #46476 and #45316
   - Test with other known duplicate pairs
