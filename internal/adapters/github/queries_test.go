package github

import (
	"errors"
	"testing"
	"time"
)

func TestConvertToIssue(t *testing.T) {
	input := GQLIssue{
		Number:    123,
		Title:     "Crash on startup",
		Body:      "body",
		State:     "OPEN",
		CreatedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC),
	}
	input.Author.Login = "alice"
	input.Labels.Nodes = []struct {
		Name  string
		Color string
	}{
		{Name: "bug", Color: "d73a4a"},
	}
	input.Comments.TotalCount = 2
	input.Comments.Nodes = []struct {
		Body      string
		Author    struct{ Login string }
		CreatedAt time.Time
	}{
		{Body: "first comment"},
		{Body: "second comment"},
	}

	issue := ConvertToIssue(input)

	if issue.Number != 123 || issue.Author != "alice" || issue.CommentCount != 2 {
		t.Fatalf("unexpected converted issue: %#v", issue)
	}
	if len(issue.Labels) != 1 || issue.Labels[0].Name != "bug" {
		t.Fatalf("unexpected labels: %#v", issue.Labels)
	}
	if issue.Comments != "first comment\n\n---\n\nsecond comment" {
		t.Fatalf("unexpected comment body: %q", issue.Comments)
	}
}

func TestWithRetryInvokesCallback(t *testing.T) {
	attempts := 0
	callbacks := 0

	result, err := withRetry(func(time.Duration, int, int) {
		callbacks++
	}, func() (string, error) {
		attempts++
		if attempts == 1 {
			return "", errors.New("rate limit exceeded")
		}
		return "ok", nil
	})
	if err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
	if result != "ok" {
		t.Fatalf("unexpected result %q", result)
	}
	if callbacks != 1 {
		t.Fatalf("expected one callback, got %d", callbacks)
	}
}

func TestWithRetryStopsOnNonRateLimitError(t *testing.T) {
	attempts := 0

	_, err := withRetry[string](nil, func() (string, error) {
		attempts++
		return "", errors.New("bad request")
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if attempts != 1 {
		t.Fatalf("expected one attempt, got %d", attempts)
	}
}
