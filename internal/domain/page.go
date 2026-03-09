package domain

type IssuePage struct {
	TotalCount  int
	HasNextPage bool
	NextCursor  string
	Issues      []Issue
}
