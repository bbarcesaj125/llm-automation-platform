package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bbarcesaj125/llm-automation-platform/services/llm-service/internal/domain"
)

type fakeProvider struct {
	request  GenerateRequest
	response GenerateResponse
	err      error
}

func (f *fakeProvider) Generate(_ context.Context, request GenerateRequest) (GenerateResponse, error) {
	f.request = request
	if f.err != nil {
		return GenerateResponse{}, f.err
	}
	return f.response, nil
}

type fakePromptLoader struct {
	capability string
	version    string
	prompt     string
	err        error
}

func (f *fakePromptLoader) Load(capability, version string) (string, error) {
	f.capability = capability
	f.version = version
	if f.err != nil {
		return "", f.err
	}
	return f.prompt, nil
}

func testArticles() []domain.Article {
	return []domain.Article{
		{ID: "a1", Title: "First", URL: "https://example.com/a1", Content: "Alpha"},
		{ID: "a2", Title: "Second", URL: "https://example.com/a2", Content: "Beta"},
	}
}

func TestRankArticlesSuccess(t *testing.T) {
	provider := &fakeProvider{response: GenerateResponse{
		Content:  `{"rankings":[{"article_id":"a2","score":90,"reason":"More relevant","category":"engineering"},{"article_id":"a1","score":40,"reason":"Less relevant","category":"security"}]}`,
		Provider: "openrouter",
		Model:    "test-model",
	}}
	loader := &fakePromptLoader{prompt: "rank system prompt"}
	svc := New(provider, loader)

	result, metadata, err := svc.RankArticles(context.Background(), testArticles(), "")
	if err != nil {
		t.Fatalf("RankArticles returned error: %v", err)
	}
	if loader.capability != "rank_articles" || loader.version != "v3" {
		t.Fatalf("prompt loader called with %q/%q", loader.capability, loader.version)
	}
	if provider.request.SystemPrompt != "rank system prompt" || !strings.Contains(provider.request.UserPrompt, `"id":"a1"`) {
		t.Fatalf("unexpected provider request: %+v", provider.request)
	}
	if len(result.Rankings) != 2 || result.Rankings[0].ArticleID != "a2" || result.Rankings[0].Score != 90 || result.Rankings[0].Category != "engineering" {
		t.Fatalf("unexpected rankings: %+v", result.Rankings)
	}
	if metadata.PromptVersion != "v3" || metadata.Provider != "openrouter" || metadata.Model != "test-model" {
		t.Fatalf("unexpected metadata: %+v", metadata)
	}
}

func TestRankArticlesUsesPromptAliasesAndMapsBack(t *testing.T) {
	articles := []domain.Article{
		{ID: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Title: "First"},
		{ID: "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210", Title: "Second"},
	}
	provider := &fakeProvider{response: GenerateResponse{
		Content:  `{"rankings":[{"article_id":"a1","score":80,"reason":"Relevant"},{"article_id":"a2","score":60,"reason":"Also relevant"}]}`,
		Provider: "openrouter",
		Model:    "test-model",
	}}
	svc := New(provider, &fakePromptLoader{prompt: "prompt"})

	result, _, err := svc.RankArticles(context.Background(), articles, "v1")
	if err != nil {
		t.Fatalf("RankArticles returned error: %v", err)
	}
	if strings.Contains(provider.request.UserPrompt, articles[0].ID) {
		t.Fatalf("provider prompt should use short aliases, got: %s", provider.request.UserPrompt)
	}
	if !strings.Contains(provider.request.UserPrompt, `"id":"a1"`) {
		t.Fatalf("provider prompt missing alias id: %s", provider.request.UserPrompt)
	}
	if result.Rankings[0].ArticleID != articles[0].ID || result.Rankings[1].ArticleID != articles[1].ID {
		t.Fatalf("rankings did not map back to real IDs: %+v", result.Rankings)
	}
	if result.Rankings[0].Category != "other" {
		t.Fatalf("legacy prompt should default category to other: %+v", result.Rankings)
	}
}

func TestClusterStoriesSuccess(t *testing.T) {
	articles := []domain.ClusterInputArticle{
		{Article: domain.Article{ID: "a1", Title: "Original", URL: "https://example.com/a1"}, RankScore: 80, RankCategory: "ai"},
		{Article: domain.Article{ID: "a2", Title: "Benchmark", URL: "https://example.com/a2"}, RankScore: 70, RankCategory: "ai"},
		{Article: domain.Article{ID: "a3", Title: "Brief", URL: "https://example.com/a3"}, RankScore: 60, RankCategory: "ai"},
	}
	provider := &fakeProvider{response: GenerateResponse{
		Content:  `{"clusters":[{"topic":"Model release","articles":[{"article_id":"a1","role":"primary"},{"article_id":"a2","role":"supporting","distinct_value":"Adds independent benchmark data"},{"article_id":"a3","role":"duplicate"}]}]}`,
		Provider: "openrouter",
		Model:    "test-model",
	}}
	loader := &fakePromptLoader{prompt: "cluster system prompt"}
	svc := New(provider, loader)

	result, metadata, err := svc.ClusterStories(context.Background(), articles, "")
	if err != nil {
		t.Fatalf("ClusterStories returned error: %v", err)
	}
	if loader.capability != "cluster_stories" || loader.version != "v1" {
		t.Fatalf("prompt loader called with %q/%q", loader.capability, loader.version)
	}
	if !strings.Contains(provider.request.UserPrompt, `"id":"a1"`) || !strings.Contains(provider.request.UserPrompt, `"rank_score":80`) {
		t.Fatalf("unexpected user prompt: %s", provider.request.UserPrompt)
	}
	if len(result.Clusters) != 1 || result.Clusters[0].Topic != "Model release" || len(result.Clusters[0].Articles) != 3 {
		t.Fatalf("unexpected clusters: %+v", result.Clusters)
	}
	if result.Clusters[0].Articles[0].Role != "primary" || result.Clusters[0].Articles[1].DistinctValue != "Adds independent benchmark data" {
		t.Fatalf("unexpected assignments: %+v", result.Clusters[0].Articles)
	}
	if metadata.PromptVersion != "v1" || metadata.Provider != "openrouter" || metadata.Model != "test-model" {
		t.Fatalf("unexpected metadata: %+v", metadata)
	}
}

func TestClusterStoriesInvalidOutput(t *testing.T) {
	articles := []domain.ClusterInputArticle{
		{Article: domain.Article{ID: "a1", Title: "First"}},
		{Article: domain.Article{ID: "a2", Title: "Second"}},
	}
	tests := []struct {
		name    string
		content string
	}{
		{name: "malformed json", content: "not json"},
		{name: "empty clusters", content: `{"clusters":[]}`},
		{name: "missing article", content: `{"clusters":[{"topic":"T","articles":[{"article_id":"a1","role":"primary"}]}]}`},
		{name: "unknown article", content: `{"clusters":[{"topic":"T","articles":[{"article_id":"a1","role":"primary"},{"article_id":"a2","role":"duplicate"},{"article_id":"a3","role":"duplicate"}]}]}`},
		{name: "duplicate article", content: `{"clusters":[{"topic":"T","articles":[{"article_id":"a1","role":"primary"},{"article_id":"a1","role":"duplicate"}]},{"topic":"U","articles":[{"article_id":"a2","role":"primary"}]}]}`},
		{name: "missing primary", content: `{"clusters":[{"topic":"T","articles":[{"article_id":"a1","role":"duplicate"},{"article_id":"a2","role":"supporting","distinct_value":"Adds data"}]}]}`},
		{name: "multiple primary", content: `{"clusters":[{"topic":"T","articles":[{"article_id":"a1","role":"primary"},{"article_id":"a2","role":"primary"}]}]}`},
		{name: "invalid role", content: `{"clusters":[{"topic":"T","articles":[{"article_id":"a1","role":"lead"},{"article_id":"a2","role":"duplicate"}]}]}`},
		{name: "supporting missing value", content: `{"clusters":[{"topic":"T","articles":[{"article_id":"a1","role":"primary"},{"article_id":"a2","role":"supporting"}]}]}`},
		{name: "empty topic", content: `{"clusters":[{"topic":" ","articles":[{"article_id":"a1","role":"primary"},{"article_id":"a2","role":"duplicate"}]}]}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			provider := &fakeProvider{response: GenerateResponse{Content: test.content, Provider: "openrouter", Model: "test-model"}}
			svc := New(provider, &fakePromptLoader{prompt: "prompt"})
			_, _, err := svc.ClusterStories(context.Background(), articles, "v1")
			var appErr *Error
			if !errors.As(err, &appErr) || appErr.Code != "llm_invalid_output" || !appErr.Retryable {
				t.Fatalf("error = %#v, want retryable llm_invalid_output", err)
			}
		})
	}
}

func TestClusterStoriesInputValidation(t *testing.T) {
	svc := New(&fakeProvider{}, &fakePromptLoader{prompt: "prompt"})
	if _, _, err := svc.ClusterStories(context.Background(), nil, "v1"); !hasCode(err, "invalid_request") {
		t.Fatalf("empty articles error = %v", err)
	}
	duplicate := []domain.ClusterInputArticle{{Article: domain.Article{ID: "a1"}}, {Article: domain.Article{ID: "a1"}}}
	if _, _, err := svc.ClusterStories(context.Background(), duplicate, "v1"); !hasCode(err, "invalid_request") {
		t.Fatalf("duplicate articles error = %v", err)
	}
	if _, _, err := svc.ClusterStories(context.Background(), []domain.ClusterInputArticle{{Article: domain.Article{ID: "a1"}}}, "bad"); !hasCode(err, "invalid_request") {
		t.Fatalf("bad version error = %v", err)
	}
}

func TestRankArticlesInvalidOutput(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{name: "malformed json", content: "not json"},
		{name: "missing score", content: `{"rankings":[{"article_id":"a1","reason":"why","category":"ai"},{"article_id":"a2","score":5,"reason":"why","category":"ai"}]}`},
		{name: "missing category", content: `{"rankings":[{"article_id":"a1","score":5,"reason":"why"},{"article_id":"a2","score":5,"reason":"why","category":"ai"}]}`},
		{name: "invalid category", content: `{"rankings":[{"article_id":"a1","score":5,"reason":"why","category":"health"},{"article_id":"a2","score":5,"reason":"why","category":"ai"}]}`},
		{name: "missing article", content: `{"rankings":[{"article_id":"a1","score":5,"reason":"why","category":"ai"}]}`},
		{name: "unknown article", content: `{"rankings":[{"article_id":"a1","score":5,"reason":"why","category":"ai"},{"article_id":"a2","score":5,"reason":"why","category":"ai"},{"article_id":"a3","score":5,"reason":"why","category":"ai"}]}`},
		{name: "score out of range", content: `{"rankings":[{"article_id":"a1","score":101,"reason":"why","category":"ai"},{"article_id":"a2","score":5,"reason":"why","category":"ai"}]}`},
		{name: "empty reason", content: `{"rankings":[{"article_id":"a1","score":5,"reason":"","category":"ai"},{"article_id":"a2","score":5,"reason":"why","category":"ai"}]}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			provider := &fakeProvider{response: GenerateResponse{Content: test.content, Provider: "openrouter", Model: "test-model"}}
			svc := New(provider, &fakePromptLoader{prompt: "prompt"})
			_, _, err := svc.RankArticles(context.Background(), testArticles(), "v3")
			var appErr *Error
			if !errors.As(err, &appErr) || appErr.Code != "llm_invalid_output" || !appErr.Retryable {
				t.Fatalf("error = %#v, want retryable llm_invalid_output", err)
			}
		})
	}
}

func TestSummarizeArticlesSuccess(t *testing.T) {
	provider := &fakeProvider{response: GenerateResponse{
		Content:  `{"summaries":[{"article_id":"a1","summary":"Alpha summary"},{"article_id":"a2","summary":"Beta summary"}]}`,
		Provider: "openrouter",
		Model:    "test-model",
	}}
	loader := &fakePromptLoader{prompt: "summary prompt"}
	svc := New(provider, loader)

	result, metadata, err := svc.SummarizeArticles(context.Background(), testArticles(), "v2")
	if err != nil {
		t.Fatalf("SummarizeArticles returned error: %v", err)
	}
	if loader.capability != "summarize_articles" || loader.version != "v2" {
		t.Fatalf("prompt loader called with %q/%q", loader.capability, loader.version)
	}
	if len(result.Summaries) != 2 || result.Summaries[0].Summary != "Alpha summary" {
		t.Fatalf("unexpected summaries: %+v", result.Summaries)
	}
	if metadata.PromptVersion != "v2" {
		t.Fatalf("prompt version = %q, want v2", metadata.PromptVersion)
	}
}

func TestSummarizeArticlesDiscussionSummary(t *testing.T) {
	articles := []domain.Article{
		{ID: "a1", Title: "First", DiscussionExcerpt: "Commenters debated the performance trade-offs."},
	}
	provider := &fakeProvider{response: GenerateResponse{
		Content:  `{"editorial_intro":"This week was dominated by performance debates.","email_subject":"Performance debates & AI policy","preheader":"A weekly look at performance and policy.","summaries":[{"article_id":"a1","summary":"Alpha summary","discussion_summary":"Commenters argued the benchmark omits cold-start costs, while others said that workload is unrealistic.","category":"ai"}]}`,
		Provider: "openrouter",
		Model:    "test-model",
	}}
	loader := &fakePromptLoader{prompt: "summary prompt"}
	svc := New(provider, loader)

	result, metadata, err := svc.SummarizeArticles(context.Background(), articles, "")
	if err != nil {
		t.Fatalf("SummarizeArticles returned error: %v", err)
	}
	if loader.version != "v10" || metadata.PromptVersion != "v10" {
		t.Fatalf("prompt version = %q / %q, want v10", loader.version, metadata.PromptVersion)
	}
	if result.EditorialIntro != "This week was dominated by performance debates." || result.Summaries[0].Category != "ai" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.EmailSubject != "Performance debates & AI policy" || result.Preheader != "A weekly look at performance and policy." {
		t.Fatalf("unexpected email metadata: %+v", result)
	}
	if result.Summaries[0].DiscussionSummary != "Commenters argued the benchmark omits cold-start costs, while others said that workload is unrealistic." {
		t.Fatalf("discussion summary = %q", result.Summaries[0].DiscussionSummary)
	}

	provider.response.Content = `{"editorial_intro":"Intro.","email_subject":"Hook","preheader":"Preview text","summaries":[{"article_id":"a1","summary":"Alpha summary","category":"ai"}]}`
	noDiscussion, _, err := svc.SummarizeArticles(context.Background(), articles, "")
	if err != nil {
		t.Fatalf("empty discussion summary should be allowed: %v", err)
	}
	if noDiscussion.Summaries[0].DiscussionSummary != "" {
		t.Fatalf("discussion summary = %q, want empty", noDiscussion.Summaries[0].DiscussionSummary)
	}

	provider.response.Content = `{"editorial_intro":"Intro.","email_subject":"Hook","preheader":"Preview text","summaries":[{"article_id":"a1","summary":"Alpha summary","discussion_summary":"Commenters discussed whether the release is good or bad.","category":"ai"}]}`
	if _, _, err := svc.SummarizeArticles(context.Background(), articles, ""); !hasCode(err, "llm_invalid_output") {
		t.Fatalf("generic discussion summary error = %v", err)
	}

	provider.response.Content = `{"editorial_intro":"Intro.","email_subject":"Hook","preheader":"Preview text","summaries":[{"article_id":"a1","summary":"The linked page itself contains mostly site boilerplate.","discussion_summary":"Discussion.","category":"ai"}]}`
	if _, _, err := svc.SummarizeArticles(context.Background(), articles, ""); !hasCode(err, "llm_invalid_output") {
		t.Fatalf("meta commentary leak error = %v", err)
	}
}

func TestSummarizeArticlesInvalidOutput(t *testing.T) {
	provider := &fakeProvider{response: GenerateResponse{Content: `{"summaries":[{"article_id":"a1","summary":"ok"}]}`}}
	svc := New(provider, &fakePromptLoader{prompt: "prompt"})
	_, _, err := svc.SummarizeArticles(context.Background(), testArticles(), "v1")
	var appErr *Error
	if !errors.As(err, &appErr) || appErr.Code != "llm_invalid_output" {
		t.Fatalf("error = %#v, want llm_invalid_output", err)
	}
}

func TestInputValidation(t *testing.T) {
	provider := &fakeProvider{}
	svc := New(provider, &fakePromptLoader{prompt: "prompt"})

	if _, _, err := svc.RankArticles(context.Background(), nil, "v1"); !hasCode(err, "invalid_request") {
		t.Fatalf("empty articles error = %v", err)
	}
	duplicate := []domain.Article{{ID: "a1"}, {ID: "a1"}}
	if _, _, err := svc.RankArticles(context.Background(), duplicate, "v1"); !hasCode(err, "invalid_request") {
		t.Fatalf("duplicate articles error = %v", err)
	}
	if _, _, err := svc.RankArticles(context.Background(), testArticles(), "bad"); !hasCode(err, "invalid_request") {
		t.Fatalf("bad version error = %v", err)
	}
}

func TestProviderErrorPropagates(t *testing.T) {
	providerErr := NewError("llm_rate_limited", "rate limited", true)
	svc := New(&fakeProvider{err: providerErr}, &fakePromptLoader{prompt: "prompt"})
	_, _, err := svc.RankArticles(context.Background(), testArticles(), "v1")
	var appErr *Error
	if !errors.As(err, &appErr) || appErr.Code != "llm_rate_limited" || !appErr.Retryable {
		t.Fatalf("error = %#v, want propagated provider error", err)
	}
}

func TestPromptErrorPropagates(t *testing.T) {
	loaderErr := NewError("prompt_not_found", "prompt missing", false)
	svc := New(&fakeProvider{}, &fakePromptLoader{err: loaderErr})
	_, _, err := svc.RankArticles(context.Background(), testArticles(), "v9")
	if !hasCode(err, "prompt_not_found") {
		t.Fatalf("error = %v, want prompt_not_found", err)
	}
}

func hasCode(err error, code string) bool {
	var appErr *Error
	return errors.As(err, &appErr) && appErr.Code == code
}
