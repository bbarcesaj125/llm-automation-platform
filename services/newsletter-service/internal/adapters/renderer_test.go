package adapters

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/domain"
)

func TestTemplateRendererEscapesAndIsDeterministic(t *testing.T) {
	renderer, err := NewTemplateRenderer("https://automation.youssef.here/v1/newsletter/latest")
	if err != nil {
		t.Fatalf("NewTemplateRenderer returned error: %v", err)
	}
	published := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	newsletter := domain.Newsletter{
		Title:     `<script>alert("x")</script>`,
		Intro:     `The week in tech & "ideas".`,
		Preheader: `A preview & "summary" for the inbox.`,
		Sections: []domain.Section{{
			ArticleID:          "a1",
			Title:              `Title <b>bold</b>`,
			URL:                "https://example.com/?a=1&b=2",
			PublishedAt:        &published,
			DiscussionURL:      "https://news.ycombinator.com/item?id=123",
			DiscussionLabel:    "HN discussion",
			Category:           "ai",
			CategoryLabel:      "AI",
			CategoryBackground: "#FFF0E5",
			CategoryText:       "#B54708",
			Summary:            `Summary & "quotes"`,
			DiscussionSummary:  `Discussion & <script>alert(1)</script>`,
			Related: []domain.RelatedArticle{{
				ArticleID: "a2",
				Title:     `Related <i>title</i>`,
				URL:       "https://example.org/related?a=1&b=2",
				Source:    `Example & Co`,
				Note:      `Adds "benchmark" data`,
			}},
		}},
	}

	first, err := renderer.Render(context.Background(), newsletter)
	if err != nil {
		t.Fatalf("Render returned error: %v", err)
	}
	second, err := renderer.Render(context.Background(), newsletter)
	if err != nil {
		t.Fatalf("second Render returned error: %v", err)
	}
	if first != second {
		t.Fatal("rendering is not deterministic")
	}
	if strings.Contains(first, "<script>") || strings.Contains(first, "<b>bold</b>") {
		t.Fatalf("unescaped HTML in output: %s", first)
	}
	if !strings.Contains(first, "&lt;script&gt;") || !strings.Contains(first, "Summary &amp; &#34;quotes&#34;") {
		t.Fatalf("expected escaped content in output: %s", first)
	}
	if !strings.Contains(first, `href="https://example.com/?a=1&amp;b=2"`) {
		t.Fatalf("expected escaped URL in output: %s", first)
	}
	if !strings.Contains(first, "From the discussion") || strings.Contains(first, "<script>alert(1)</script>") {
		t.Fatalf("expected escaped discussion summary in output: %s", first)
	}
	if !strings.Contains(first, "Dec 27, 2026") || !strings.Contains(first, "HN discussion") || !strings.Contains(first, `href="https://news.ycombinator.com/item?id=123"`) {
		t.Fatalf("expected article date and discussion link in output: %s", first)
	}
	if !strings.Contains(first, "The week in tech &amp; &#34;ideas&#34;.") || !strings.Contains(first, "background:#FFF0E5") || !strings.Contains(first, "AI") {
		t.Fatalf("expected escaped intro and category label in output: %s", first)
	}
	if !strings.Contains(first, "A preview &amp; &#34;summary&#34; for the inbox.") || !strings.Contains(first, "Top story") || !strings.Contains(first, "background:#171717") || !strings.Contains(first, "7px 7px 0 #FF6B2C") {
		t.Fatalf("expected preheader and featured card styling in output: %s", first)
	}
	if !strings.Contains(first, "More on this story") || !strings.Contains(first, "Related &lt;i&gt;title&lt;/i&gt;") || !strings.Contains(first, `href="https://example.org/related?a=1&amp;b=2"`) || !strings.Contains(first, "Example &amp; Co") || !strings.Contains(first, "Adds &#34;benchmark&#34; data") {
		t.Fatalf("expected related links in output: %s", first)
	}
	if strings.Contains(first, "Related <i>title</i>") {
		t.Fatalf("unescaped related title in output: %s", first)
	}
}
