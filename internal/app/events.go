package app

import "github.com/mchisolm0/gh-ddupes/internal/domain"

type Event interface {
	isEvent()
}

type IssuesLoaded struct {
	Issues        []domain.Issue
	OpenCount     int
	ClosedCount   int
	FromCache     bool
	HasMoreComing bool
}

func (IssuesLoaded) isEvent() {}

type IndexProgress struct {
	Indexed int
	Total   int
	Done    bool
}

func (IndexProgress) isEvent() {}

type RefreshProgress struct {
	Progress      int
	Total         int
	NewIssues     int
	UpdatedIssues int
	Done          bool
}

func (RefreshProgress) isEvent() {}

type SemanticProgress struct {
	Current  int
	Total    int
	Done     bool
	Provider string
}

func (SemanticProgress) isEvent() {}

type DuplicatesFound struct {
	Source     domain.Issue
	Duplicates []domain.DuplicateMatch
}

func (DuplicatesFound) isEvent() {}

type ActionCompleted struct {
	Message string
}

func (ActionCompleted) isEvent() {}

type WarningRaised struct {
	Message string
}

func (WarningRaised) isEvent() {}

type Failed struct {
	Operation string
	Err       error
}

func (Failed) isEvent() {}
