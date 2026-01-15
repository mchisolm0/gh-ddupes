package main

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
)

// Rate limit retry configuration
const (
	maxRetries        = 5
	initialBackoff    = 5 * time.Second
	maxBackoff        = 2 * time.Minute
	backoffMultiplier = 2.0
)

// isRateLimitError checks if an error is a rate limit error
func isRateLimitError(err error) bool {
	if err == nil {
		return false
	}
	errStr := strings.ToLower(err.Error())
	return strings.Contains(errStr, "rate limit") ||
		strings.Contains(errStr, "ratelimit") ||
		strings.Contains(errStr, "secondary rate limit") ||
		strings.Contains(errStr, "api rate limit") ||
		strings.Contains(errStr, "abuse detection") ||
		strings.Contains(errStr, "retry") ||
		strings.Contains(errStr, "403")
}

// withRetry executes a function with exponential backoff retry on rate limit errors
func withRetry[T any](operation func() (T, error)) (T, error) {
	var result T
	var err error
	backoff := initialBackoff

	for attempt := 0; attempt <= maxRetries; attempt++ {
		result, err = operation()
		if err == nil {
			return result, nil
		}

		if !isRateLimitError(err) {
			return result, err
		}

		if attempt == maxRetries {
			log.Printf("Rate limit: max retries (%d) exceeded", maxRetries)
			return result, fmt.Errorf("rate limit exceeded after %d retries: %w", maxRetries, err)
		}

		log.Printf("Rate limit hit, waiting %v before retry (attempt %d/%d)", backoff, attempt+1, maxRetries)
		time.Sleep(backoff)

		// Exponential backoff with cap
		backoff = time.Duration(float64(backoff) * backoffMultiplier)
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}

	return result, err
}

// GraphQL query to fetch issues with labels and comments in a single request
const issuesQuery = `
query FetchIssues($owner: String!, $name: String!, $cursor: String, $first: Int!) {
  repository(owner: $owner, name: $name) {
    issues(first: $first, after: $cursor, orderBy: {field: CREATED_AT, direction: DESC}, states: [OPEN, CLOSED]) {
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
        createdAt
        updatedAt
        author {
          login
        }
        labels(first: 20) {
          nodes {
            name
            color
          }
        }
        comments(first: 50) {
          totalCount
          nodes {
            body
            author {
              login
            }
            createdAt
          }
        }
      }
    }
  }
}
`

// Query to fetch only open issues (for incremental refresh)
const openIssuesQuery = `
query FetchOpenIssues($owner: String!, $name: String!, $cursor: String, $first: Int!, $since: DateTime) {
  repository(owner: $owner, name: $name) {
    issues(first: $first, after: $cursor, orderBy: {field: UPDATED_AT, direction: DESC}, states: [OPEN], filterBy: {since: $since}) {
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
        createdAt
        updatedAt
        author {
          login
        }
        labels(first: 20) {
          nodes {
            name
            color
          }
        }
        comments(first: 50) {
          totalCount
          nodes {
            body
            author {
              login
            }
            createdAt
          }
        }
      }
    }
  }
}
`

// Query to get issue count without fetching all issues
const issueCountQuery = `
query GetIssueCount($owner: String!, $name: String!) {
  repository(owner: $owner, name: $name) {
    issues(states: [OPEN, CLOSED]) {
      totalCount
    }
  }
}
`

// GQLResponse is the root response from GitHub's GraphQL API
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

// GQLIssue represents a single issue from the GraphQL response
type GQLIssue struct {
	Number    int
	Title     string
	Body      string
	State     string
	CreatedAt time.Time
	UpdatedAt time.Time
	Author    struct {
		Login string
	}
	Labels struct {
		Nodes []struct {
			Name  string
			Color string
		}
	}
	Comments struct {
		TotalCount int
		Nodes      []struct {
			Body   string
			Author struct {
				Login string
			}
			CreatedAt time.Time
		}
	}
}

// IssueCountResponse is for the simple count query
type IssueCountResponse struct {
	Repository struct {
		Issues struct {
			TotalCount int
		}
	}
}

// GitHubClient wraps the GraphQL client
type GitHubClient struct {
	client *api.GraphQLClient
}

// NewGitHubClient creates a new GraphQL client for GitHub
func NewGitHubClient() (*GitHubClient, error) {
	client, err := api.NewGraphQLClient(api.ClientOptions{
		Timeout: 30 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("creating GraphQL client: %w", err)
	}
	return &GitHubClient{client: client}, nil
}

// FetchIssues fetches a page of issues from the repository with rate limit retry
func (c *GitHubClient) FetchIssues(owner, repo, cursor string, first int) (*GQLResponse, error) {
	variables := map[string]interface{}{
		"owner":  owner,
		"name":   repo,
		"cursor": cursor,
		"first":  first,
	}

	return withRetry(func() (*GQLResponse, error) {
		var response GQLResponse
		if err := c.client.Do(issuesQuery, variables, &response); err != nil {
			return nil, fmt.Errorf("fetching issues: %w", err)
		}
		return &response, nil
	})
}

// FetchOpenIssuesSince fetches open issues updated since the given time with rate limit retry
func (c *GitHubClient) FetchOpenIssuesSince(owner, repo, cursor string, first int, since time.Time) (*GQLResponse, error) {
	variables := map[string]interface{}{
		"owner":  owner,
		"name":   repo,
		"cursor": cursor,
		"first":  first,
		"since":  since.Format(time.RFC3339),
	}

	return withRetry(func() (*GQLResponse, error) {
		var response GQLResponse
		if err := c.client.Do(openIssuesQuery, variables, &response); err != nil {
			return nil, fmt.Errorf("fetching open issues: %w", err)
		}
		return &response, nil
	})
}

// GetIssueCount returns the total number of issues in a repository with rate limit retry
func (c *GitHubClient) GetIssueCount(owner, repo string) (int, error) {
	variables := map[string]interface{}{
		"owner": owner,
		"name":  repo,
	}

	resp, err := withRetry(func() (*IssueCountResponse, error) {
		var response IssueCountResponse
		if err := c.client.Do(issueCountQuery, variables, &response); err != nil {
			return nil, fmt.Errorf("getting issue count: %w", err)
		}
		return &response, nil
	})
	if err != nil {
		return 0, err
	}

	return resp.Repository.Issues.TotalCount, nil
}

// ConvertToGitHubIssue converts a GraphQL issue to our internal format
func ConvertToGitHubIssue(gqlIssue GQLIssue) GitHubIssue {
	// Extract label names
	labels := make([]string, len(gqlIssue.Labels.Nodes))
	for i, label := range gqlIssue.Labels.Nodes {
		labels[i] = label.Name
	}

	// Combine comments into a single string
	var comments []string
	for _, comment := range gqlIssue.Comments.Nodes {
		comments = append(comments, comment.Body)
	}
	commentsStr := joinNotEmpty("\n\n---\n\n", comments...)

	// Extract author (may be nil for deleted users)
	author := ""
	if gqlIssue.Author.Login != "" {
		author = gqlIssue.Author.Login
	}

	return GitHubIssue{
		Number:       gqlIssue.Number,
		Title:        gqlIssue.Title,
		Body:         gqlIssue.Body,
		Labels:       labels,
		State:        gqlIssue.State,
		Comments:     commentsStr,
		Author:       author,
		CreatedAt:    gqlIssue.CreatedAt,
		UpdatedAt:    gqlIssue.UpdatedAt,
		CommentCount: gqlIssue.Comments.TotalCount,
	}
}

// joinNotEmpty joins strings, skipping empty ones
func joinNotEmpty(sep string, parts ...string) string {
	var nonEmpty []string
	for _, p := range parts {
		if p != "" {
			nonEmpty = append(nonEmpty, p)
		}
	}
	if len(nonEmpty) == 0 {
		return ""
	}
	result := nonEmpty[0]
	for i := 1; i < len(nonEmpty); i++ {
		result += sep + nonEmpty[i]
	}
	return result
}
