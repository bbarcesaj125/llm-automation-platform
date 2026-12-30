package domain

import "time"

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
}

type RankedArticle struct {
	ArticleID string
	Score     int
	Reason    string
	Category  string
}

type RankResult struct {
	Rankings []RankedArticle
}

type SummarizedArticle struct {
	ArticleID         string
	Summary           string
	DiscussionSummary string
	Category          string
}

type SummarizeResult struct {
	EditorialIntro string
	EmailSubject   string
	Preheader      string
	Summaries      []SummarizedArticle
}

type ClusterInputArticle struct {
	Article
	RankScore    int
	RankCategory string
	RankReason   string
}

type ClusterAssignment struct {
	ArticleID     string
	Role          string
	DistinctValue string
}

type StoryCluster struct {
	Topic    string
	Articles []ClusterAssignment
}

type ClusterResult struct {
	Clusters []StoryCluster
}
