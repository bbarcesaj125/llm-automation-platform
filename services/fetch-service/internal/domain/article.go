package domain

import "time"

type Source struct {
	Type      string
	URL       string
	Days      int
	MinPoints int
	Limit     int
	Priority  int
}

type Article struct {
	ID                string
	Title             string
	URL               string
	Source            string
	DiscussionURL     string
	PublishedAt       *time.Time
	Content           string
	DiscussionExcerpt string
	Points            int
	Comments          int
	Tags              []string
	SourcePriority    int
}
