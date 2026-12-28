package domain

type Section struct {
	ArticleID         string
	Title             string
	URL               string
	Summary           string
	DiscussionSummary string
}

type Newsletter struct {
	Title    string
	Sections []Section
}
