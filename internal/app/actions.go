package app

import (
	"context"
	"fmt"
)

func (s *Service) MarkDuplicate(issueNumber int) <-chan Event {
	ch := make(chan Event, 1)

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer close(ch)
		s.configureRateLimitCallback(ch)

		if err := s.actions.AddLabelToIssue(context.Background(), s.repo, issueNumber, "duplicate"); err != nil {
			ch <- Failed{Operation: "mark duplicate", Err: err}
			return
		}

		ch <- ActionCompleted{Message: fmt.Sprintf("Marked #%d as duplicate", issueNumber)}
	}()

	return ch
}

func (s *Service) AddDuplicateComment(issueNumber int, sourceIssueNumber int) <-chan Event {
	ch := make(chan Event, 1)

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer close(ch)
		s.configureRateLimitCallback(ch)

		comment := fmt.Sprintf("This issue appears to be a duplicate of #%d.", sourceIssueNumber)
		if err := s.actions.AddCommentToIssue(context.Background(), s.repo, issueNumber, comment); err != nil {
			ch <- Failed{Operation: "add duplicate comment", Err: err}
			return
		}

		ch <- ActionCompleted{Message: fmt.Sprintf("Added comment to #%d linking to #%d", issueNumber, sourceIssueNumber)}
	}()

	return ch
}

func (s *Service) CloseIssue(issueNumber int) <-chan Event {
	ch := make(chan Event, 1)

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer close(ch)
		s.configureRateLimitCallback(ch)

		if err := s.actions.CloseIssue(context.Background(), s.repo, issueNumber); err != nil {
			ch <- Failed{Operation: "close issue", Err: err}
			return
		}

		ch <- ActionCompleted{Message: fmt.Sprintf("Closed issue #%d", issueNumber)}
	}()

	return ch
}
