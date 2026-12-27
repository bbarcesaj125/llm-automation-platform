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
	template *htmltemplate.Template
}

func NewTemplateRenderer() (*TemplateRenderer, error) {
	content, err := templates.Files.ReadFile("newsletter.html")
	if err != nil {
		return nil, fmt.Errorf("read newsletter template: %w", err)
	}
	parsed, err := htmltemplate.New("newsletter").Parse(string(content))
	if err != nil {
		return nil, fmt.Errorf("parse newsletter template: %w", err)
	}
	return &TemplateRenderer{template: parsed}, nil
}

func (r *TemplateRenderer) Render(ctx context.Context, newsletter domain.Newsletter) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var buffer bytes.Buffer
	if err := r.template.Execute(&buffer, newsletter); err != nil {
		return "", fmt.Errorf("execute newsletter template: %w", err)
	}
	return buffer.String(), nil
}
