package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/domain"
)

type stubRenderer struct {
	result string
	err    error
	got    domain.Newsletter
}

func (s *stubRenderer) Render(_ context.Context, newsletter domain.Newsletter) (string, error) {
	s.got = newsletter
	if s.err != nil {
		return "", s.err
	}
	return s.result, nil
}

type stubSender struct {
	got domain.EmailMessage
	err error
}

func (s *stubSender) Send(_ context.Context, message domain.EmailMessage) (int, error) {
	s.got = message
	if s.err != nil {
		return 0, s.err
	}
	return len(message.To), nil
}

func sampleNewsletter() domain.Newsletter {
	return domain.Newsletter{
		Title: " Weekly Update ",
		Sections: []domain.Section{{
			ArticleID: "a1",
			Title:     " First ",
			URL:       "https://example.com/a1",
			Summary:   " Short summary ",
		}},
	}
}

func TestBuildNormalizesAndRenders(t *testing.T) {
	renderer := &stubRenderer{result: "<html>ok</html>"}
	svc := New(renderer, &stubSender{})

	html, err := svc.Build(context.Background(), sampleNewsletter())
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}
	if html != "<html>ok</html>" {
		t.Fatalf("html = %q", html)
	}
	if renderer.got.Title != "Weekly Update" || renderer.got.Sections[0].Title != "First" || renderer.got.Sections[0].Summary != "Short summary" {
		t.Fatalf("normalized newsletter = %+v", renderer.got)
	}
}

func TestBuildValidationErrors(t *testing.T) {
	svc := New(&stubRenderer{}, &stubSender{})
	tests := []struct {
		name       string
		newsletter domain.Newsletter
	}{
		{name: "empty title", newsletter: domain.Newsletter{Title: " ", Sections: sampleNewsletter().Sections}},
		{name: "no sections", newsletter: domain.Newsletter{Title: "Title"}},
		{name: "missing article id", newsletter: domain.Newsletter{Title: "Title", Sections: []domain.Section{{Title: "t", Summary: "s"}}}},
		{name: "missing summary", newsletter: domain.Newsletter{Title: "Title", Sections: []domain.Section{{ArticleID: "a1", Title: "t"}}}},
		{name: "javascript url", newsletter: domain.Newsletter{Title: "Title", Sections: []domain.Section{{ArticleID: "a1", Title: "t", Summary: "s", URL: "javascript:alert(1)"}}}},
		{name: "relative url", newsletter: domain.Newsletter{Title: "Title", Sections: []domain.Section{{ArticleID: "a1", Title: "t", Summary: "s", URL: "/relative"}}}},
		{name: "title too long", newsletter: domain.Newsletter{Title: strings.Repeat("a", 201), Sections: sampleNewsletter().Sections}},
		{name: "summary too long", newsletter: domain.Newsletter{Title: "Title", Sections: []domain.Section{{ArticleID: "a1", Title: "t", Summary: strings.Repeat("a", 2001)}}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := svc.Build(context.Background(), test.newsletter)
			var appErr *Error
			if !errors.As(err, &appErr) || appErr.Code != "invalid_request" {
				t.Fatalf("error = %#v, want invalid_request", err)
			}
		})
	}
}

func TestBuildNormalizesRelatedArticles(t *testing.T) {
	renderer := &stubRenderer{result: "<html>ok</html>"}
	svc := New(renderer, &stubSender{})
	newsletter := sampleNewsletter()
	newsletter.Sections[0].Related = []domain.RelatedArticle{{
		ArticleID: " a2 ",
		Title:     " Related ",
		URL:       " https://example.com/a2 ",
		Source:    " Example ",
		Note:      " Adds data ",
	}}
	if _, err := svc.Build(context.Background(), newsletter); err != nil {
		t.Fatalf("Build returned error: %v", err)
	}
	related := renderer.got.Sections[0].Related
	if len(related) != 1 || related[0].ArticleID != "a2" || related[0].Title != "Related" || related[0].URL != "https://example.com/a2" || related[0].Source != "Example" || related[0].Note != "Adds data" {
		t.Fatalf("normalized related = %+v", related)
	}
}

func TestBuildRelatedValidationErrors(t *testing.T) {
	svc := New(&stubRenderer{}, &stubSender{})
	base := func(related []domain.RelatedArticle) domain.Newsletter {
		newsletter := sampleNewsletter()
		newsletter.Sections[0].Related = related
		return newsletter
	}
	valid := func(id, url string) domain.RelatedArticle {
		return domain.RelatedArticle{ArticleID: id, Title: "Related", URL: url, Note: "Adds data"}
	}
	tests := []struct {
		name       string
		newsletter domain.Newsletter
	}{
		{name: "too many related", newsletter: base([]domain.RelatedArticle{
			valid("a2", "https://example.com/a2"),
			valid("a3", "https://example.com/a3"),
			valid("a4", "https://example.com/a4"),
		})},
		{name: "duplicate primary id", newsletter: base([]domain.RelatedArticle{valid("a1", "https://example.com/a2")})},
		{name: "duplicate primary url", newsletter: base([]domain.RelatedArticle{valid("a2", "https://example.com/a1")})},
		{name: "duplicate related url", newsletter: base([]domain.RelatedArticle{
			valid("a2", "https://example.com/a2"),
			valid("a3", "https://example.com/a2"),
		})},
		{name: "invalid url", newsletter: base([]domain.RelatedArticle{valid("a2", "javascript:alert(1)")})},
		{name: "missing note", newsletter: base([]domain.RelatedArticle{{ArticleID: "a2", Title: "Related", URL: "https://example.com/a2"}})},
		{name: "note too long", newsletter: base([]domain.RelatedArticle{{ArticleID: "a2", Title: "Related", URL: "https://example.com/a2", Note: strings.Repeat("a", 121)}})},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := svc.Build(context.Background(), test.newsletter)
			var appErr *Error
			if !errors.As(err, &appErr) || appErr.Code != "invalid_request" {
				t.Fatalf("error = %#v, want invalid_request", err)
			}
		})
	}
}

func TestBuildRendererError(t *testing.T) {
	svc := New(&stubRenderer{err: errors.New("boom")}, &stubSender{})
	_, err := svc.Build(context.Background(), sampleNewsletter())
	var appErr *Error
	if !errors.As(err, &appErr) || appErr.Code != "render_failed" {
		t.Fatalf("error = %#v, want render_failed", err)
	}
}

func TestSendNewsletterValidationAndDelegation(t *testing.T) {
	sender := &stubSender{}
	svc := New(&stubRenderer{}, sender)

	count, err := svc.SendNewsletter(context.Background(), domain.EmailMessage{
		To:      []string{" first@example.com ", "second@example.com"},
		Subject: " Weekly ",
		HTML:    "<html>body</html>",
	})
	if err != nil {
		t.Fatalf("SendNewsletter returned error: %v", err)
	}
	if count != 2 || sender.got.Subject != "Weekly" || sender.got.To[0] != "first@example.com" {
		t.Fatalf("unexpected send: count=%d message=%+v", count, sender.got)
	}

	tests := []struct {
		name    string
		message domain.EmailMessage
	}{
		{name: "empty recipients", message: domain.EmailMessage{Subject: "s", HTML: "h"}},
		{name: "invalid recipient", message: domain.EmailMessage{To: []string{"not-an-email"}, Subject: "s", HTML: "h"}},
		{name: "empty subject", message: domain.EmailMessage{To: []string{"a@example.com"}, HTML: "h"}},
		{name: "newline subject", message: domain.EmailMessage{To: []string{"a@example.com"}, Subject: "a\r\nb", HTML: "h"}},
		{name: "empty html", message: domain.EmailMessage{To: []string{"a@example.com"}, Subject: "s"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := svc.SendNewsletter(context.Background(), test.message)
			var appErr *Error
			if !errors.As(err, &appErr) || appErr.Code != "invalid_request" {
				t.Fatalf("error = %#v, want invalid_request", err)
			}
		})
	}
}
