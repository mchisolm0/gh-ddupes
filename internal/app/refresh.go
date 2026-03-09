package app

import (
	"context"
	"fmt"
	"time"

	"github.com/mchisolm0/gh-ddupes/internal/domain"
)

func (s *Service) Refresh(full bool) <-chan Event {
	ch := make(chan Event, 32)

	if !s.beginOperation() {
		ch <- WarningRaised{Message: "background operation already running"}
		close(ch)
		return ch
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer close(ch)
		defer s.endOperation()
		s.configureRateLimitCallback(ch)

		s.runRefresh(context.Background(), ch, full)
	}()

	return ch
}

func (s *Service) runRefresh(ctx context.Context, ch chan<- Event, full bool) {
	since := time.Now().Add(-24 * time.Hour)
	if full {
		since = time.Time{}
	}

	page, err := s.source.FetchOpenIssuesSince(ctx, s.repo, "", 0, since)
	if err != nil {
		ch <- Failed{Operation: "refresh count", Err: err}
		return
	}

	totalToRefresh := page.TotalCount
	if totalToRefresh == 0 {
		ch <- RefreshProgress{Progress: 0, Total: 0, Done: true}
		return
	}

	cursor := ""
	totalNewIssues := 0
	totalUpdatedIssues := 0
	progress := 0

	for {
		page, err := s.source.FetchOpenIssuesSince(ctx, s.repo, cursor, defaultPageSize, since)
		if err != nil {
			ch <- Failed{Operation: "refresh issues", Err: err}
			return
		}

		if len(page.Issues) == 0 {
			ch <- RefreshProgress{
				Progress:      progress,
				Total:         totalToRefresh,
				NewIssues:     totalNewIssues,
				UpdatedIssues: totalUpdatedIssues,
				Done:          true,
			}
			return
		}

		var pageNewIssues []domain.Issue
		var pageUpdatedIssues []domain.Issue
		for _, issue := range page.Issues {
			existing, getErr := s.store.GetIssue(issue.Number)
			if getErr != nil {
				ch <- WarningRaised{Message: fmt.Sprintf("could not check cached issue #%d: %v", issue.Number, getErr)}
			}

			if existing == nil {
				pageNewIssues = append(pageNewIssues, issue)
				if err := s.keyword.IndexSingle(issue); err != nil {
					ch <- WarningRaised{Message: fmt.Sprintf("could not index issue #%d: %v", issue.Number, err)}
				}
				continue
			}

			pageUpdatedIssues = append(pageUpdatedIssues, issue)
			if err := s.keyword.UpdateSingle(issue); err != nil {
				ch <- WarningRaised{Message: fmt.Sprintf("could not update issue #%d: %v", issue.Number, err)}
			}
		}

		if len(pageNewIssues) > 0 {
			if err := s.store.UpdateIssues(pageNewIssues); err != nil {
				ch <- WarningRaised{Message: fmt.Sprintf("could not store new issues: %v", err)}
			}
		}
		if len(pageUpdatedIssues) > 0 {
			if err := s.store.UpdateIssues(pageUpdatedIssues); err != nil {
				ch <- WarningRaised{Message: fmt.Sprintf("could not store updated issues: %v", err)}
			}
		}

		totalNewIssues += len(pageNewIssues)
		totalUpdatedIssues += len(pageUpdatedIssues)
		progress += len(page.Issues)

		if progress%refreshListBatch == 0 || !page.HasNextPage {
			s.emitIssuesLoaded(ch, false, page.HasNextPage)
		}

		ch <- RefreshProgress{
			Progress:      progress,
			Total:         totalToRefresh,
			NewIssues:     totalNewIssues,
			UpdatedIssues: totalUpdatedIssues,
			Done:          !page.HasNextPage,
		}

		if !page.HasNextPage {
			metadata, _ := s.store.GetMetadata()
			if metadata == nil {
				metadata = &domain.CacheMetadata{}
			}
			metadata.LastOpenRefresh = time.Now()
			if err := s.store.SaveMetadata(metadata); err != nil {
				ch <- WarningRaised{Message: fmt.Sprintf("could not save refresh metadata: %v", err)}
			}
			s.runSemanticIndexing(ctx, ch)
			return
		}

		cursor = page.NextCursor
	}
}
