package domain

import "time"

type CacheMetadata struct {
	Owner           string    `json:"owner"`
	Repo            string    `json:"repo"`
	LastFullRefresh time.Time `json:"last_full_refresh"`
	LastOpenRefresh time.Time `json:"last_open_refresh"`
	OpenCount       int       `json:"open_count"`
	ClosedCount     int       `json:"closed_count"`
	TotalIssues     int       `json:"total_issues"`
	IndexedIssues   int       `json:"indexed_issues"`
	IsComplete      bool      `json:"is_complete"`
	LastCursor      string    `json:"last_cursor"`
	Version         int       `json:"version"`
}
