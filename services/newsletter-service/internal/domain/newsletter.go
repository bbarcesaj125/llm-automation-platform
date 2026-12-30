package domain

import "time"

type RelatedArticle struct {
	ArticleID string
	Title     string
	URL       string
	Source    string
	Note      string
}

type Section struct {
	ArticleID          string
	Title              string
	URL                string
	PublishedAt        *time.Time
	DiscussionURL      string
	DiscussionLabel    string
	Category           string
	CategoryLabel      string
	CategoryBackground string
	CategoryText       string
	Summary            string
	DiscussionSummary  string
	Related            []RelatedArticle
}

type Newsletter struct {
	Title     string
	Intro     string
	Preheader string
	Sections  []Section
}
