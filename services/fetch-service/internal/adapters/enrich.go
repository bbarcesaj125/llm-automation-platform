package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"codeberg.org/readeck/go-readability/v2"
	"golang.org/x/net/html"

	"github.com/bbarcesaj125/llm-automation-platform/services/fetch-service/internal/service"
)

const (
	maxExtractedPageRunes   = 12000
	maxHNCommentCount       = 15
	maxHNCommentChars       = 5000
	maxLobstersCommentCount = 15
	maxLobstersCommentChars = 5000
)

func (f *Fetcher) FetchPageText(ctx context.Context, pageURL string) (string, error) {
	parsedURL, err := url.Parse(strings.TrimSpace(pageURL))
	if err != nil {
		return "", service.NewError("invalid_feed_url", "invalid page url", false)
	}
	if err := f.validateURL(parsedURL); err != nil {
		return "", service.NewError("invalid_feed_url", "page url is not allowed", false)
	}
	payload, err := f.get(ctx, parsedURL.String(), "text/html, application/xhtml+xml;q=0.9, */*;q=0.8")
	if err != nil {
		return "", err
	}
	if text, ok := ExtractReadableText(payload, parsedURL); ok {
		return truncateRunes(text, maxExtractedPageRunes), nil
	}
	text, err := ExtractArticleText(payload)
	if err != nil {
		return "", service.NewError("fetch_invalid_response", "page could not be parsed", false)
	}
	return text, nil
}

// ExtractReadableText uses go-readability first and returns false when the
// result is missing or too short to be useful.
func ExtractReadableText(payload []byte, pageURL *url.URL) (string, bool) {
	article, err := readability.FromReader(bytes.NewReader(payload), pageURL)
	if err != nil || article.Node == nil {
		return "", false
	}
	var buffer bytes.Buffer
	if err := article.RenderText(&buffer); err != nil {
		return "", false
	}
	text := strings.Join(strings.Fields(buffer.String()), " ")
	if len([]rune(text)) < 200 {
		return "", false
	}
	return text, true
}

type hnItem struct {
	ID       int      `json:"id"`
	Text     string   `json:"text"`
	Children []hnItem `json:"children"`
}

func (f *Fetcher) FetchHNDiscussion(ctx context.Context, itemID string) (string, error) {
	payload, err := f.get(ctx, f.hnItemURLPrefix+url.PathEscape(itemID), "application/json")
	if err != nil {
		return "", err
	}
	var item hnItem
	if err := json.Unmarshal(payload, &item); err != nil {
		return "", service.NewError("fetch_invalid_response", "Hacker News discussion could not be parsed", false)
	}
	comments := make([]string, 0, maxHNCommentCount)
	remaining := maxHNCommentChars
	collectHNComments(item.Children, &comments, &remaining)
	return strings.Join(comments, "\n\n"), nil
}

func collectHNComments(nodes []hnItem, comments *[]string, remaining *int) {
	queue := append([]hnItem(nil), nodes...)
	for len(queue) > 0 && len(*comments) < maxHNCommentCount && *remaining > 0 {
		node := queue[0]
		queue = queue[1:]
		queue = append(queue, node.Children...)
		text := cleanText(node.Text)
		if text == "" {
			continue
		}
		limit := 700
		runes := []rune(text)
		if len(runes) > limit {
			runes = runes[:limit]
		}
		*comments = append(*comments, string(runes))
		*remaining -= len(runes)
	}
}

type lobstersStoryDetail struct {
	Comments []lobstersComment `json:"comments"`
}

type lobstersComment struct {
	CommentPlain string `json:"comment_plain"`
	Comment      string `json:"comment"`
	Score        int    `json:"score"`
	IsDeleted    bool   `json:"is_deleted"`
	IsModerated  bool   `json:"is_moderated"`
}

func (f *Fetcher) FetchLobstersDiscussion(ctx context.Context, storyID string) (string, error) {
	payload, err := f.get(ctx, f.lobstersStoryURL+url.PathEscape(storyID)+".json", "application/json")
	if err != nil {
		return "", err
	}
	var story lobstersStoryDetail
	if err := json.Unmarshal(payload, &story); err != nil {
		return "", service.NewError("fetch_invalid_response", "Lobsters discussion could not be parsed", false)
	}
	comments := make([]string, 0, maxLobstersCommentCount)
	remaining := maxLobstersCommentChars
	for _, comment := range story.Comments {
		if len(comments) >= maxLobstersCommentCount || remaining <= 0 {
			break
		}
		if comment.IsDeleted || comment.IsModerated {
			continue
		}
		text := cleanText(comment.CommentPlain)
		if text == "" {
			text = cleanText(comment.Comment)
		}
		if text == "" {
			continue
		}
		limit := 700
		runes := []rune(text)
		if len(runes) > limit {
			runes = runes[:limit]
		}
		comments = append(comments, string(runes))
		remaining -= len(runes)
	}
	return strings.Join(comments, "\n\n"), nil
}

var skipHTMLTags = map[string]struct{}{
	"script":   {},
	"style":    {},
	"noscript": {},
	"svg":      {},
	"iframe":   {},
	"nav":      {},
	"header":   {},
	"footer":   {},
	"aside":    {},
	"form":     {},
	"button":   {},
	"select":   {},
	"textarea": {},
	"dialog":   {},
}

var blockHTMLTags = map[string]struct{}{
	"p":          {},
	"h1":         {},
	"h2":         {},
	"h3":         {},
	"h4":         {},
	"h5":         {},
	"h6":         {},
	"li":         {},
	"pre":        {},
	"blockquote": {},
	"figcaption": {},
}

var noisyClassTokens = []string{
	"advert",
	"cookie",
	"footer",
	"header",
	"nav",
	"newsletter",
	"promo",
	"related",
	"share",
	"sidebar",
	"social",
}

func ExtractArticleText(payload []byte) (string, error) {
	document, err := html.Parse(bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("parse html: %w", err)
	}

	candidates := make([]*html.Node, 0, 2)
	findContentCandidates(document, &candidates)
	best := bestTextNode(candidates)
	if best == nil {
		best = findBody(document)
	}
	if best == nil {
		best = document
	}

	var blocks []string
	collectBlocks(best, &blocks)
	text := strings.Join(blocks, "\n\n")
	if strings.TrimSpace(text) == "" {
		text = rawText(best)
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("no article text found")
	}
	return truncateRunes(text, maxExtractedPageRunes), nil
}

func findContentCandidates(node *html.Node, candidates *[]*html.Node) {
	if node.Type == html.ElementNode {
		tag := strings.ToLower(node.Data)
		if tag == "article" || tag == "main" {
			*candidates = append(*candidates, node)
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		findContentCandidates(child, candidates)
	}
}

func bestTextNode(nodes []*html.Node) *html.Node {
	var best *html.Node
	bestLen := 0
	for _, node := range nodes {
		length := len(rawText(node))
		if length > bestLen {
			best = node
			bestLen = length
		}
	}
	if bestLen < 200 {
		return nil
	}
	return best
}

func findBody(node *html.Node) *html.Node {
	if node.Type == html.ElementNode && strings.ToLower(node.Data) == "body" {
		return node
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if found := findBody(child); found != nil {
			return found
		}
	}
	return nil
}

func collectBlocks(node *html.Node, blocks *[]string) {
	if node.Type == html.ElementNode {
		tag := strings.ToLower(node.Data)
		if _, skip := skipHTMLTags[tag]; skip || noisyNode(node) {
			return
		}
		if _, block := blockHTMLTags[tag]; block {
			text := rawText(node)
			if text != "" {
				*blocks = append(*blocks, text)
			}
			return
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		collectBlocks(child, blocks)
	}
}

func rawText(node *html.Node) string {
	var builder strings.Builder
	var walk func(*html.Node)
	walk = func(current *html.Node) {
		if current.Type == html.ElementNode {
			tag := strings.ToLower(current.Data)
			if _, skip := skipHTMLTags[tag]; skip || noisyNode(current) {
				return
			}
		}
		if current.Type == html.TextNode {
			builder.WriteString(current.Data)
			builder.WriteByte(' ')
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return strings.Join(strings.Fields(builder.String()), " ")
}

func noisyNode(node *html.Node) bool {
	for _, attr := range node.Attr {
		key := strings.ToLower(attr.Key)
		if key != "class" && key != "id" {
			continue
		}
		value := strings.ToLower(attr.Val)
		for _, token := range noisyClassTokens {
			if strings.Contains(value, token) {
				return true
			}
		}
	}
	return false
}
