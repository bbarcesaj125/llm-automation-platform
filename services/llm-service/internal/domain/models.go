package domain

import "time"

type Article struct {
	ID          string
	Title       string
	URL         string
	Source      string
	PublishedAt *time.Time
	Content     string
}

type RankedArticle struct {
	ArticleID string
	Score     int
	Reason    string
}

type RankResult struct {
	Rankings []RankedArticle
}

type SummarizedArticle struct {
	ArticleID string
	Summary   string
}

type SummarizeResult struct {
	Summaries []SummarizedArticle
}
