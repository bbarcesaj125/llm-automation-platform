package adapters

import (
	"bytes"
	"context"
	"fmt"
	htmltemplate "html/template"

	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/internal/domain"
	"github.com/bbarcesaj125/llm-automation-platform/services/newsletter-service/templates"
)

type TemplateRenderer struct {
	template   *htmltemplate.Template
	previewURL string
}

type newsletterTemplateData struct {
	Title      string
	Intro      string
	Preheader  string
	Sections   []domain.Section
	PreviewURL string
}

func NewTemplateRenderer(previewURL string) (*TemplateRenderer, error) {
	content, err := templates.Files.ReadFile("newsletter.html")
	if err != nil {
		return nil, fmt.Errorf("read newsletter template: %w", err)
	}
	parsed, err := htmltemplate.New("newsletter").Parse(string(content))
	if err != nil {
		return nil, fmt.Errorf("parse newsletter template: %w", err)
	}
	return &TemplateRenderer{template: parsed, previewURL: previewURL}, nil
}

func (r *TemplateRenderer) Render(ctx context.Context, newsletter domain.Newsletter) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var buffer bytes.Buffer
	data := newsletterTemplateData{
		Title:      newsletter.Title,
		Intro:      newsletter.Intro,
		Preheader:  newsletter.Preheader,
		Sections:   newsletter.Sections,
		PreviewURL: r.previewURL,
	}
	if err := r.template.Execute(&buffer, data); err != nil {
		return "", fmt.Errorf("execute newsletter template: %w", err)
	}
	return buffer.String(), nil
}
