package domain

type DuplicateMatch struct {
	Issue      Issue
	Score      float64
	MatchScore string
}

type SemanticMatch struct {
	IssueNumber int
	Score       float32
}
