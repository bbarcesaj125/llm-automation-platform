package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/bbarcesaj125/llm-automation-platform/internal/platform/httpserver"
	"github.com/bbarcesaj125/llm-automation-platform/services/llm-service/internal/domain"
	"github.com/bbarcesaj125/llm-automation-platform/services/llm-service/internal/service"
)

const maxRequestBodyBytes = 2 << 20

type Handler struct {
	service *service.Service
	logger  *slog.Logger
}

func NewHandler(svc *service.Service, logger *slog.Logger) *Handler {
	return &Handler{service: svc, logger: logger}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/rank-articles", h.rankArticles)
	mux.HandleFunc("POST /v1/summarize-articles", h.summarizeArticles)
	mux.HandleFunc("POST /v1/cluster-stories", h.clusterStories)
}

type articleInput struct {
	ID                string     `json:"id"`
	Title             string     `json:"title,omitempty"`
	URL               string     `json:"url,omitempty"`
	Source            string     `json:"source,omitempty"`
	DiscussionURL     string     `json:"discussion_url,omitempty"`
	PublishedAt       *time.Time `json:"published_at,omitempty"`
	Content           string     `json:"content"`
	DiscussionExcerpt string     `json:"discussion_excerpt,omitempty"`
	Points            int        `json:"points,omitempty"`
	Comments          int        `json:"comments,omitempty"`
	Tags              []string   `json:"tags,omitempty"`
}

type articlesRequest struct {
	Articles      []articleInput `json:"articles"`
	PromptVersion string         `json:"prompt_version,omitempty"`
}

type clusterArticleInput struct {
	articleInput
	RankScore    int    `json:"rank_score,omitempty"`
	RankCategory string `json:"rank_category,omitempty"`
	RankReason   string `json:"rank_reason,omitempty"`
}

type clusterRequest struct {
	Articles      []clusterArticleInput `json:"articles"`
	PromptVersion string                `json:"prompt_version,omitempty"`
}

type clusterAssignmentResponse struct {
	ArticleID     string `json:"article_id"`
	Role          string `json:"role"`
	DistinctValue string `json:"distinct_value,omitempty"`
}

type storyClusterResponse struct {
	Topic    string                      `json:"topic"`
	Articles []clusterAssignmentResponse `json:"articles"`
}

type clusterStoriesResponse struct {
	Clusters []storyClusterResponse `json:"clusters"`
	Metadata metadataResponse       `json:"metadata"`
}

type metadataResponse struct {
	PromptVersion string `json:"prompt_version"`
	Provider      string `json:"provider"`
	Model         string `json:"model"`
}

type rankedArticleResponse struct {
	ArticleID string `json:"article_id"`
	Score     int    `json:"score"`
	Reason    string `json:"reason"`
	Category  string `json:"category"`
}

type rankArticlesResponse struct {
	Rankings []rankedArticleResponse `json:"rankings"`
	Metadata metadataResponse        `json:"metadata"`
}

type summarizedArticleResponse struct {
	ArticleID         string `json:"article_id"`
	Summary           string `json:"summary"`
	DiscussionSummary string `json:"discussion_summary,omitempty"`
	Category          string `json:"category,omitempty"`
}

type summarizeArticlesResponse struct {
	EditorialIntro string                      `json:"editorial_intro,omitempty"`
	EmailSubject   string                      `json:"email_subject,omitempty"`
	Preheader      string                      `json:"preheader,omitempty"`
	Summaries      []summarizedArticleResponse `json:"summaries"`
	Metadata       metadataResponse            `json:"metadata"`
}

func toDomainArticles(inputs []articleInput) []domain.Article {
	articles := make([]domain.Article, 0, len(inputs))
	for _, input := range inputs {
		articles = append(articles, domain.Article{
			ID:                input.ID,
			Title:             input.Title,
			URL:               input.URL,
			Source:            input.Source,
			DiscussionURL:     input.DiscussionURL,
			PublishedAt:       input.PublishedAt,
			Content:           input.Content,
			DiscussionExcerpt: input.DiscussionExcerpt,
			Points:            input.Points,
			Comments:          input.Comments,
			Tags:              input.Tags,
		})
	}
	return articles
}

func toMetadataResponse(metadata service.Metadata) metadataResponse {
	return metadataResponse{
		PromptVersion: metadata.PromptVersion,
		Provider:      metadata.Provider,
		Model:         metadata.Model,
	}
}

func (h *Handler) rankArticles(w http.ResponseWriter, r *http.Request) {
	const operation = "rank_articles"

	if _, ok := h.requireCorrelation(w, r, operation); !ok {
		return
	}
	var request articlesRequest
	if err := decodeJSON(w, r, &request); err != nil {
		h.writeDecodeError(w, r, operation, err)
		return
	}
	result, metadata, err := h.service.RankArticles(r.Context(), toDomainArticles(request.Articles), request.PromptVersion)
	if err != nil {
		h.writeServiceError(w, r, operation, err)
		return
	}
	rankings := make([]rankedArticleResponse, 0, len(result.Rankings))
	for _, ranking := range result.Rankings {
		rankings = append(rankings, rankedArticleResponse{
			ArticleID: ranking.ArticleID,
			Score:     ranking.Score,
			Reason:    ranking.Reason,
			Category:  ranking.Category,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, rankArticlesResponse{
		Rankings: rankings,
		Metadata: toMetadataResponse(metadata),
	})
}

func (h *Handler) clusterStories(w http.ResponseWriter, r *http.Request) {
	const operation = "cluster_stories"

	if _, ok := h.requireCorrelation(w, r, operation); !ok {
		return
	}
	var request clusterRequest
	if err := decodeJSON(w, r, &request); err != nil {
		h.writeDecodeError(w, r, operation, err)
		return
	}
	articles := make([]domain.ClusterInputArticle, 0, len(request.Articles))
	for _, input := range request.Articles {
		articles = append(articles, domain.ClusterInputArticle{
			Article: domain.Article{
				ID:                input.ID,
				Title:             input.Title,
				URL:               input.URL,
				Source:            input.Source,
				DiscussionURL:     input.DiscussionURL,
				PublishedAt:       input.PublishedAt,
				Content:           input.Content,
				DiscussionExcerpt: input.DiscussionExcerpt,
				Points:            input.Points,
				Comments:          input.Comments,
				Tags:              input.Tags,
			},
			RankScore:    input.RankScore,
			RankCategory: input.RankCategory,
			RankReason:   input.RankReason,
		})
	}
	result, metadata, err := h.service.ClusterStories(r.Context(), articles, request.PromptVersion)
	if err != nil {
		h.writeServiceError(w, r, operation, err)
		return
	}
	clusters := make([]storyClusterResponse, 0, len(result.Clusters))
	for _, cluster := range result.Clusters {
		assignments := make([]clusterAssignmentResponse, 0, len(cluster.Articles))
		for _, assignment := range cluster.Articles {
			assignments = append(assignments, clusterAssignmentResponse{
				ArticleID:     assignment.ArticleID,
				Role:          assignment.Role,
				DistinctValue: assignment.DistinctValue,
			})
		}
		clusters = append(clusters, storyClusterResponse{
			Topic:    cluster.Topic,
			Articles: assignments,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, clusterStoriesResponse{
		Clusters: clusters,
		Metadata: toMetadataResponse(metadata),
	})
}

func (h *Handler) summarizeArticles(w http.ResponseWriter, r *http.Request) {
	const operation = "summarize_articles"

	if _, ok := h.requireCorrelation(w, r, operation); !ok {
		return
	}
	var request articlesRequest
	if err := decodeJSON(w, r, &request); err != nil {
		h.writeDecodeError(w, r, operation, err)
		return
	}
	result, metadata, err := h.service.SummarizeArticles(r.Context(), toDomainArticles(request.Articles), request.PromptVersion)
	if err != nil {
		h.writeServiceError(w, r, operation, err)
		return
	}
	summaries := make([]summarizedArticleResponse, 0, len(result.Summaries))
	for _, summary := range result.Summaries {
		summaries = append(summaries, summarizedArticleResponse{
			ArticleID:         summary.ArticleID,
			Summary:           summary.Summary,
			DiscussionSummary: summary.DiscussionSummary,
			Category:          summary.Category,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, summarizeArticlesResponse{
		EditorialIntro: result.EditorialIntro,
		EmailSubject:   result.EmailSubject,
		Preheader:      result.Preheader,
		Summaries:      summaries,
		Metadata:       toMetadataResponse(metadata),
	})
}

func (h *Handler) requireCorrelation(w http.ResponseWriter, r *http.Request, operation string) (httpserver.Correlation, bool) {
	correlation := httpserver.CorrelationFromContext(r.Context())
	if validationErr := httpserver.ValidateCorrelation(correlation, true); validationErr != nil {
		h.writeError(w, r, operation, http.StatusBadRequest, validationErr.Code, validationErr.Message, false)
		return httpserver.Correlation{}, false
	}
	return correlation, true
}

func (h *Handler) writeServiceError(w http.ResponseWriter, r *http.Request, operation string, err error) {
	var appErr *service.Error
	if errors.As(err, &appErr) {
		h.writeError(w, r, operation, statusForErrorCode(appErr.Code), appErr.Code, appErr.Message, appErr.Retryable)
		return
	}
	correlation := httpserver.CorrelationFromContext(r.Context())
	h.logger.Error("request failed",
		"operation", operation,
		"run_id", correlation.RunID,
		"step_id", correlation.StepID,
		"error_code", "internal_error",
		"error", err,
	)
	httpserver.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error", true)
}

func statusForErrorCode(code string) int {
	switch code {
	case "invalid_request":
		return http.StatusBadRequest
	case "request_too_large":
		return http.StatusRequestEntityTooLarge
	case "llm_rate_limited":
		return http.StatusTooManyRequests
	case "llm_provider_timeout":
		return http.StatusGatewayTimeout
	case "prompt_not_found", "prompt_load_failed":
		return http.StatusInternalServerError
	case "llm_auth_error", "llm_provider_error", "llm_provider_unavailable", "llm_invalid_response", "llm_invalid_output":
		return http.StatusBadGateway
	default:
		return http.StatusInternalServerError
	}
}

func (h *Handler) writeDecodeError(w http.ResponseWriter, r *http.Request, operation string, err error) {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		h.writeError(w, r, operation, http.StatusRequestEntityTooLarge, "request_too_large", "request body is too large", false)
		return
	}
	h.writeError(w, r, operation, http.StatusBadRequest, "invalid_request", "invalid JSON request body", false)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, operation string, status int, code, message string, retryable bool) {
	correlation := httpserver.CorrelationFromContext(r.Context())
	h.logger.Warn("request failed",
		"operation", operation,
		"status", status,
		"error_code", code,
		"run_id", correlation.RunID,
		"step_id", correlation.StepID,
	)
	httpserver.WriteError(w, status, code, message, retryable)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain a single JSON value")
	}
	return nil
}
