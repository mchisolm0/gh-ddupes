package domain

import "time"

type IssueState string

const (
	IssueStateOpen   IssueState = "open"
	IssueStateClosed IssueState = "closed"
)

type RepoRef struct {
	Owner string
	Name  string
}

type Label struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

type Issue struct {
	Number       int       `json:"number"`
	Title        string    `json:"title"`
	Body         string    `json:"body"`
	Labels       []Label   `json:"labels"`
	State        string    `json:"state"`
	Comments     string    `json:"comments"`
	Author       string    `json:"author"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	CommentCount int       `json:"comment_count"`
}

func (i Issue) LabelNames() []string {
	names := make([]string, len(i.Labels))
	for idx, label := range i.Labels {
		names[idx] = label.Name
	}
	return names
}

func (i Issue) IsOpen() bool {
	return i.State == string(IssueStateOpen) || i.State == "OPEN"
}

func (i Issue) IsClosed() bool {
	return i.State == string(IssueStateClosed) || i.State == "CLOSED"
}
