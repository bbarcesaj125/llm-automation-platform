package domain

import "time"

type Source struct {
	Type string
	URL  string
}

type Article struct {
	ID          string
	Title       string
	URL         string
	Source      string
	PublishedAt *time.Time
	Content     string
}
