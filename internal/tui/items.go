package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/list"
)

type IssueItem struct {
	issue GitHubIssue
}

func (i IssueItem) StatusIcon() string {
	if i.issue.IsOpen() {
		return "●"
	}
	return "✗"
}

func (i IssueItem) Title() string {
	labels := ""
	if len(i.issue.Labels) > 0 {
		labels = fmt.Sprintf(" [%s]", joinStrings(i.issue.LabelNames(), ", "))
	}
	return fmt.Sprintf("%s #%d - %s%s", i.StatusIcon(), i.issue.Number, i.issue.Title, labels)
}

func (i IssueItem) Description() string {
	preview := i.issue.Body
	if len(preview) > 120 {
		preview = preview[:120] + "..."
	}
	return preview
}

func (i IssueItem) FilterValue() string {
	return i.issue.Title
}

type DuplicateItem struct {
	result DuplicateResult
}

func (d DuplicateItem) Title() string {
	return fmt.Sprintf("#%d - %s (Similarity: %s)",
		d.result.Issue.Number,
		d.result.Issue.Title,
		d.result.MatchScore)
}

func (d DuplicateItem) Description() string {
	labels := ""
	if len(d.result.Issue.Labels) > 0 {
		labels = fmt.Sprintf("Labels: %s | ", joinStrings(d.result.Issue.LabelNames(), ", "))
	}
	preview := d.result.Issue.Body
	if len(preview) > 100 {
		preview = preview[:100] + "..."
	}
	return fmt.Sprintf("%sState: %s\n%s", labels, d.result.Issue.State, preview)
}

func (d DuplicateItem) FilterValue() string {
	return d.result.Issue.Title
}

func (m *Model) createIssueList(issues []GitHubIssue) list.Model {
	items := make([]list.Item, len(issues))
	for i, issue := range issues {
		items[i] = IssueItem{issue: issue}
	}

	width := m.width
	height := m.height
	if width == 0 {
		width = defaultWidth
	}
	if height == 0 {
		height = defaultHeight
	}

	l := list.New(items, list.NewDefaultDelegate(), width, height-5)
	l.SetStatusBarItemName("issue", "issues")
	l.SetShowTitle(false)
	return l
}

func (m *Model) createResultsList(duplicates []DuplicateResult) list.Model {
	items := make([]list.Item, len(duplicates))
	for i, d := range duplicates {
		items[i] = DuplicateItem{result: d}
	}

	width := m.width
	height := m.height
	if width == 0 {
		width = defaultWidth
	}
	if height == 0 {
		height = defaultHeight
	}

	l := list.New(items, list.NewDefaultDelegate(), width, height-5)
	l.SetStatusBarItemName("duplicate", "duplicates")
	if m.selectedIssue != nil {
		l.Title = fmt.Sprintf("Possible duplicates for #%d: %s", m.selectedIssue.Number, m.selectedIssue.Title)
	}
	return l
}

func (m *Model) filterIssuesByNumber(input string) {
	if input == "" {
		m.refreshIssueListForced()
		return
	}

	filteredIssues := m.filterIssues()

	var matchingIssues []GitHubIssue
	for _, issue := range filteredIssues {
		if strings.HasPrefix(fmt.Sprintf("%d", issue.Number), input) {
			matchingIssues = append(matchingIssues, issue)
		}
	}

	if len(matchingIssues) > 0 {
		items := make([]list.Item, len(matchingIssues))
		for i, issue := range matchingIssues {
			items[i] = IssueItem{issue: issue}
		}
		m.issueList.SetItems(items)
		m.issueList.Select(0)
		return
	}

	m.issueList.SetItems([]list.Item{})
}

func joinStrings(strs []string, sep string) string {
	if len(strs) == 0 {
		return ""
	}
	result := strs[0]
	for idx := 1; idx < len(strs); idx++ {
		result += sep + strs[idx]
	}
	return result
}
