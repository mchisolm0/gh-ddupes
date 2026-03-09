package github

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/mchisolm0/gh-ddupes/internal/domain"
)

// Rate limit retry configuration
const (
	maxRetries        = 5
	initialBackoff    = 5 * time.Second
	maxBackoff        = 2 * time.Minute
	backoffMultiplier = 2.0
)

// RateLimitCallback is called when a rate limit is hit
type RateLimitCallback func(waitTime time.Duration, attempt, maxRetries int)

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

// withRetry executes a function with exponential backoff retry on rate limit errors.
func withRetry[T any](callback RateLimitCallback, operation func() (T, error)) (T, error) {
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

		// Notify UI about rate limit if callback is set.
		if callback != nil {
			callback(backoff, attempt+1, maxRetries)
		}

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
	client            *api.GraphQLClient
	rateLimitCallback RateLimitCallback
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

func (c *GitHubClient) SetRateLimitCallback(callback func(waitTime time.Duration, attempt, maxRetries int)) {
	c.rateLimitCallback = callback
}

// FetchIssues fetches a page of issues from the repository with rate limit retry
func (c *GitHubClient) FetchIssues(_ context.Context, repo domain.RepoRef, cursor string, first int) (*domain.IssuePage, error) {
	variables := map[string]interface{}{
		"owner":  repo.Owner,
		"name":   repo.Name,
		"cursor": cursor,
		"first":  first,
	}

	resp, err := withRetry(c.rateLimitCallback, func() (*GQLResponse, error) {
		var response GQLResponse
		if err := c.client.Do(issuesQuery, variables, &response); err != nil {
			return nil, fmt.Errorf("fetching issues: %w", err)
		}
		return &response, nil
	})
	if err != nil {
		return nil, err
	}

	return &domain.IssuePage{
		TotalCount:  resp.Repository.Issues.TotalCount,
		HasNextPage: resp.Repository.Issues.PageInfo.HasNextPage,
		NextCursor:  resp.Repository.Issues.PageInfo.EndCursor,
		Issues:      convertIssues(resp.Repository.Issues.Nodes),
	}, nil
}

// FetchOpenIssuesSince fetches open issues updated since the given time with rate limit retry.
func (c *GitHubClient) FetchOpenIssuesSince(_ context.Context, repo domain.RepoRef, cursor string, first int, since time.Time) (*domain.IssuePage, error) {
	variables := map[string]interface{}{
		"owner":  repo.Owner,
		"name":   repo.Name,
		"cursor": cursor,
		"first":  first,
		"since":  since.Format(time.RFC3339),
	}

	resp, err := withRetry(c.rateLimitCallback, func() (*GQLResponse, error) {
		var response GQLResponse
		if err := c.client.Do(openIssuesQuery, variables, &response); err != nil {
			return nil, fmt.Errorf("fetching open issues: %w", err)
		}
		return &response, nil
	})
	if err != nil {
		return nil, err
	}

	return &domain.IssuePage{
		TotalCount:  resp.Repository.Issues.TotalCount,
		HasNextPage: resp.Repository.Issues.PageInfo.HasNextPage,
		NextCursor:  resp.Repository.Issues.PageInfo.EndCursor,
		Issues:      convertIssues(resp.Repository.Issues.Nodes),
	}, nil
}

// GetIssueCount returns the total number of issues in a repository with rate limit retry
func (c *GitHubClient) GetIssueCount(_ context.Context, repo domain.RepoRef) (int, error) {
	variables := map[string]interface{}{
		"owner": repo.Owner,
		"name":  repo.Name,
	}

	resp, err := withRetry(c.rateLimitCallback, func() (*IssueCountResponse, error) {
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

func convertIssues(nodes []GQLIssue) []domain.Issue {
	issues := make([]domain.Issue, 0, len(nodes))
	for _, node := range nodes {
		issues = append(issues, ConvertToIssue(node))
	}
	return issues
}

// ConvertToIssue converts a GraphQL issue to our internal format.
func ConvertToIssue(gqlIssue GQLIssue) domain.Issue {
	// Extract labels with colors
	labels := make([]domain.Label, len(gqlIssue.Labels.Nodes))
	for i, label := range gqlIssue.Labels.Nodes {
		labels[i] = domain.Label{
			Name:  label.Name,
			Color: label.Color,
		}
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

	return domain.Issue{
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

// GraphQL mutations for issue actions

// Mutation to add a label to an issue
const addLabelMutation = `
mutation AddLabel($issueId: ID!, $labelIds: [ID!]!) {
  addLabelsToLabelable(input: {labelableId: $issueId, labelIds: $labelIds}) {
    labelable {
      ... on Issue {
        number
      }
    }
  }
}
`

// Mutation to add a comment to an issue
const addCommentMutation = `
mutation AddComment($issueId: ID!, $body: String!) {
  addComment(input: {subjectId: $issueId, body: $body}) {
    commentEdge {
      node {
        id
      }
    }
  }
}
`

// Mutation to close an issue
const closeIssueMutation = `
mutation CloseIssue($issueId: ID!) {
  closeIssue(input: {issueId: $issueId}) {
    issue {
      number
      state
    }
  }
}
`

// Query to get issue and label node IDs
const issueNodeIDQuery = `
query GetIssueNodeID($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) {
    issue(number: $number) {
      id
      number
    }
  }
}
`

// Query to get or create a label
const labelNodeIDQuery = `
query GetLabelNodeID($owner: String!, $name: String!, $labelName: String!) {
  repository(owner: $owner, name: $name) {
    label(name: $labelName) {
      id
      name
    }
  }
}
`

// Mutation to create a label if it doesn't exist
const createLabelMutation = `
mutation CreateLabel($repoId: ID!, $name: String!, $color: String!, $description: String) {
  createLabel(input: {repositoryId: $repoId, name: $name, color: $color, description: $description}) {
    label {
      id
      name
    }
  }
}
`

// Query to get repository node ID
const repoNodeIDQuery = `
query GetRepoNodeID($owner: String!, $name: String!) {
  repository(owner: $owner, name: $name) {
    id
  }
}
`

// IssueNodeIDResponse for getting issue ID
type IssueNodeIDResponse struct {
	Repository struct {
		Issue struct {
			ID     string
			Number int
		}
	}
}

// LabelNodeIDResponse for getting label ID
type LabelNodeIDResponse struct {
	Repository struct {
		Label *struct {
			ID   string
			Name string
		}
	}
}

// RepoNodeIDResponse for getting repo ID
type RepoNodeIDResponse struct {
	Repository struct {
		ID string
	}
}

// CreateLabelResponse for create label mutation
type CreateLabelResponse struct {
	CreateLabel struct {
		Label struct {
			ID   string
			Name string
		}
	}
}

// AddLabelResponse for add label mutation
type AddLabelResponse struct {
	AddLabelsToLabelable struct {
		Labelable struct {
			Number int
		}
	}
}

// AddCommentResponse for add comment mutation
type AddCommentResponse struct {
	AddComment struct {
		CommentEdge struct {
			Node struct {
				ID string
			}
		}
	}
}

// CloseIssueResponse for close issue mutation
type CloseIssueResponse struct {
	CloseIssue struct {
		Issue struct {
			Number int
			State  string
		}
	}
}

// GetIssueNodeID returns the GraphQL node ID for an issue
func (c *GitHubClient) GetIssueNodeID(owner, repo string, number int) (string, error) {
	variables := map[string]interface{}{
		"owner":  owner,
		"name":   repo,
		"number": number,
	}

	resp, err := withRetry(c.rateLimitCallback, func() (*IssueNodeIDResponse, error) {
		var response IssueNodeIDResponse
		if err := c.client.Do(issueNodeIDQuery, variables, &response); err != nil {
			return nil, fmt.Errorf("getting issue node ID: %w", err)
		}
		return &response, nil
	})
	if err != nil {
		return "", err
	}

	if resp.Repository.Issue.ID == "" {
		return "", fmt.Errorf("issue #%d not found", number)
	}

	return resp.Repository.Issue.ID, nil
}

// GetRepoNodeID returns the GraphQL node ID for a repository
func (c *GitHubClient) GetRepoNodeID(owner, repo string) (string, error) {
	variables := map[string]interface{}{
		"owner": owner,
		"name":  repo,
	}

	resp, err := withRetry(c.rateLimitCallback, func() (*RepoNodeIDResponse, error) {
		var response RepoNodeIDResponse
		if err := c.client.Do(repoNodeIDQuery, variables, &response); err != nil {
			return nil, fmt.Errorf("getting repo node ID: %w", err)
		}
		return &response, nil
	})
	if err != nil {
		return "", err
	}

	return resp.Repository.ID, nil
}

// GetOrCreateLabel gets a label's node ID, creating it if it doesn't exist
func (c *GitHubClient) GetOrCreateLabel(owner, repo, labelName, color, description string) (string, error) {
	// First, try to get existing label
	variables := map[string]interface{}{
		"owner":     owner,
		"name":      repo,
		"labelName": labelName,
	}

	resp, err := withRetry(c.rateLimitCallback, func() (*LabelNodeIDResponse, error) {
		var response LabelNodeIDResponse
		if err := c.client.Do(labelNodeIDQuery, variables, &response); err != nil {
			return nil, fmt.Errorf("getting label node ID: %w", err)
		}
		return &response, nil
	})
	if err != nil {
		return "", err
	}

	// If label exists, return its ID
	if resp.Repository.Label != nil {
		return resp.Repository.Label.ID, nil
	}

	// Label doesn't exist, create it
	repoID, err := c.GetRepoNodeID(owner, repo)
	if err != nil {
		return "", fmt.Errorf("getting repo ID for label creation: %w", err)
	}

	createVars := map[string]interface{}{
		"repoId":      repoID,
		"name":        labelName,
		"color":       color,
		"description": description,
	}

	createResp, err := withRetry(c.rateLimitCallback, func() (*CreateLabelResponse, error) {
		var response CreateLabelResponse
		if err := c.client.Do(createLabelMutation, createVars, &response); err != nil {
			return nil, fmt.Errorf("creating label: %w", err)
		}
		return &response, nil
	})
	if err != nil {
		return "", err
	}

	return createResp.CreateLabel.Label.ID, nil
}

// AddLabelToIssue adds a label to an issue
func (c *GitHubClient) AddLabelToIssue(_ context.Context, repo domain.RepoRef, issueNumber int, labelName string) error {
	// Get issue node ID
	issueID, err := c.GetIssueNodeID(repo.Owner, repo.Name, issueNumber)
	if err != nil {
		return fmt.Errorf("getting issue ID: %w", err)
	}

	// Get or create label (using a purple color for "duplicate")
	labelID, err := c.GetOrCreateLabel(repo.Owner, repo.Name, labelName, "cfd3d7", "This issue is a duplicate")
	if err != nil {
		return fmt.Errorf("getting/creating label: %w", err)
	}

	// Add label to issue
	variables := map[string]interface{}{
		"issueId":  issueID,
		"labelIds": []string{labelID},
	}

	_, err = withRetry(c.rateLimitCallback, func() (*AddLabelResponse, error) {
		var response AddLabelResponse
		if err := c.client.Do(addLabelMutation, variables, &response); err != nil {
			return nil, fmt.Errorf("adding label: %w", err)
		}
		return &response, nil
	})

	return err
}

// AddCommentToIssue adds a comment to an issue
func (c *GitHubClient) AddCommentToIssue(_ context.Context, repo domain.RepoRef, issueNumber int, body string) error {
	// Get issue node ID
	issueID, err := c.GetIssueNodeID(repo.Owner, repo.Name, issueNumber)
	if err != nil {
		return fmt.Errorf("getting issue ID: %w", err)
	}

	variables := map[string]interface{}{
		"issueId": issueID,
		"body":    body,
	}

	_, err = withRetry(c.rateLimitCallback, func() (*AddCommentResponse, error) {
		var response AddCommentResponse
		if err := c.client.Do(addCommentMutation, variables, &response); err != nil {
			return nil, fmt.Errorf("adding comment: %w", err)
		}
		return &response, nil
	})

	return err
}

// CloseIssue closes an issue
func (c *GitHubClient) CloseIssue(_ context.Context, repo domain.RepoRef, issueNumber int) error {
	// Get issue node ID
	issueID, err := c.GetIssueNodeID(repo.Owner, repo.Name, issueNumber)
	if err != nil {
		return fmt.Errorf("getting issue ID: %w", err)
	}

	variables := map[string]interface{}{
		"issueId": issueID,
	}

	_, err = withRetry(c.rateLimitCallback, func() (*CloseIssueResponse, error) {
		var response CloseIssueResponse
		if err := c.client.Do(closeIssueMutation, variables, &response); err != nil {
			return nil, fmt.Errorf("closing issue: %w", err)
		}
		return &response, nil
	})

	return err
}
