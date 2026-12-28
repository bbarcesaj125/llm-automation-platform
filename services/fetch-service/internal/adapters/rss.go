package adapters

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/domain"
	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/service"
)

const maxArticleContentRunes = 4000

var htmlTagPattern = regexp.MustCompile(`<[^>]*>`)

type rssFeed struct {
	XMLName xml.Name `xml:"rss"`
	Channel struct {
		Title string    `xml:"title"`
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	Title          string `xml:"title"`
	Link           string `xml:"link"`
	GUID           string `xml:"guid"`
	PubDate        string `xml:"pubDate"`
	Description    string `xml:"description"`
	ContentEncoded string `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
}

type atomFeed struct {
	XMLName xml.Name    `xml:"feed"`
	Title   string      `xml:"title"`
	Entries []atomEntry `xml:"entry"`
}

type atomEntry struct {
	Title     string `xml:"title"`
	ID        string `xml:"id"`
	Updated   string `xml:"updated"`
	Published string `xml:"published"`
	Summary   string `xml:"summary"`
	Content   string `xml:"content"`
	Links     []struct {
		Href string `xml:"href,attr"`
		Rel  string `xml:"rel,attr"`
	} `xml:"link"`
}

type rawItem struct {
	Link        string
	Title       string
	Content     string
	Published   string
	SourceTitle string
}

func ParseFeed(data []byte, feedURL *url.URL) ([]domain.Article, error) {
	root, err := rootElementName(data)
	if err != nil {
		return nil, service.NewError("fetch_invalid_feed", "feed is not valid XML", false)
	}

	var items []rawItem
	switch root {
	case "rss":
		var feed rssFeed
		if err := xml.Unmarshal(data, &feed); err != nil {
			return nil, service.NewError("fetch_invalid_feed", "RSS feed could not be parsed", false)
		}
		for _, item := range feed.Channel.Items {
			content := item.ContentEncoded
			if strings.TrimSpace(content) == "" {
				content = item.Description
			}
			items = append(items, rawItem{
				Link:        item.Link,
				Title:       item.Title,
				Content:     content,
				Published:   item.PubDate,
				SourceTitle: feed.Channel.Title,
			})
		}
	case "feed":
		var feed atomFeed
		if err := xml.Unmarshal(data, &feed); err != nil {
			return nil, service.NewError("fetch_invalid_feed", "Atom feed could not be parsed", false)
		}
		for _, entry := range feed.Entries {
			link := ""
			for _, candidate := range entry.Links {
				if candidate.Rel == "" || candidate.Rel == "alternate" {
					link = candidate.Href
					break
				}
			}
			if link == "" && len(entry.Links) > 0 {
				link = entry.Links[0].Href
			}
			content := entry.Content
			if strings.TrimSpace(content) == "" {
				content = entry.Summary
			}
			published := entry.Published
			if strings.TrimSpace(published) == "" {
				published = entry.Updated
			}
			items = append(items, rawItem{
				Link:        link,
				Title:       entry.Title,
				Content:     content,
				Published:   published,
				SourceTitle: feed.Title,
			})
		}
	default:
		return nil, service.NewError("fetch_invalid_feed", "feed root element must be rss or feed", false)
	}

	return normalizeItems(items, feedURL), nil
}

func rootElementName(data []byte) (string, error) {
	decoder := xml.NewDecoder(strings.NewReader(string(data)))
	for {
		token, err := decoder.Token()
		if err != nil {
			return "", err
		}
		if start, ok := token.(xml.StartElement); ok {
			return strings.ToLower(start.Name.Local), nil
		}
	}
}

func normalizeItems(items []rawItem, feedURL *url.URL) []domain.Article {
	articles := make([]domain.Article, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	sourceName := feedURL.Host
	for _, item := range items {
		canonicalURL, err := canonicalizeURL(item.Link, feedURL)
		if err != nil {
			continue
		}
		id := articleID(canonicalURL)
		if _, duplicate := seen[id]; duplicate {
			continue
		}
		seen[id] = struct{}{}

		source := cleanText(item.SourceTitle)
		if source == "" {
			source = sourceName
		}
		article := domain.Article{
			ID:      id,
			Title:   cleanText(item.Title),
			URL:     canonicalURL,
			Source:  source,
			Content: truncateRunes(cleanText(item.Content), maxArticleContentRunes),
		}
		if article.Title == "" {
			article.Title = canonicalURL
		}
		if published := parseFeedTime(item.Published); published != nil {
			article.PublishedAt = published
		}
		articles = append(articles, article)
	}
	return articles
}

var trackingQueryKeys = map[string]struct{}{
	"fbclid":  {},
	"gclid":   {},
	"mc_cid":  {},
	"mc_eid":  {},
	"igshid":  {},
	"ref_src": {},
}

func canonicalizeURL(raw string, base *url.URL) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("missing link")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if base != nil {
		parsed = base.ResolveReference(parsed)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("unsupported scheme")
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("missing host")
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	if parsed.Path != "/" {
		parsed.Path = strings.TrimRight(parsed.Path, "/")
	}
	parsed.Fragment = ""
	if parsed.RawQuery != "" {
		query := parsed.Query()
		for key := range query {
			lowerKey := strings.ToLower(key)
			if strings.HasPrefix(lowerKey, "utm_") {
				query.Del(key)
				continue
			}
			if _, tracked := trackingQueryKeys[lowerKey]; tracked {
				query.Del(key)
			}
		}
		parsed.RawQuery = query.Encode()
	}
	return parsed.String(), nil
}

func articleID(canonicalURL string) string {
	key := canonicalURL
	if parsed, err := url.Parse(canonicalURL); err == nil {
		parsed.Scheme = "https"
		parsed.Host = strings.TrimPrefix(strings.ToLower(parsed.Host), "www.")
		if parsed.Path == "/" {
			parsed.Path = ""
		}
		key = parsed.String()
	}
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func cleanText(value string) string {
	decoded := html.UnescapeString(value)
	withoutTags := htmlTagPattern.ReplaceAllString(decoded, " ")
	return strings.Join(strings.Fields(withoutTags), " ")
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func parseFeedTime(value string) *time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	formats := []string{
		time.RFC3339,
		time.RFC3339Nano,
		time.RFC1123Z,
		time.RFC1123,
		time.RFC822Z,
		time.RFC822,
		"Mon, 2 Jan 2006 15:04:05 MST",
		"Mon, 2 Jan 2006 15:04:05 -0700",
	}
	for _, format := range formats {
		if parsed, err := time.Parse(format, value); err == nil {
			utc := parsed.UTC()
			return &utc
		}
	}
	return nil
}
