package domain

import "time"

type Section struct {
	ArticleID         string
	Title             string
	URL               string
	PublishedAt       *time.Time
	DiscussionURL     string
	DiscussionLabel   string
	Summary           string
	DiscussionSummary string
}

type Newsletter struct {
	Title    string
	Sections []Section
}
