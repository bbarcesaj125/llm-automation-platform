package adapters

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/bbarcesaj125/llm-automation-platform/services/llm-service/internal/service"
)

type FilePromptLoader struct {
	dir string
}

func NewFilePromptLoader(dir string) *FilePromptLoader {
	return &FilePromptLoader{dir: dir}
}

func (l *FilePromptLoader) Load(capability, version string) (string, error) {
	if !validPromptSegment(capability) || !validPromptVersion(version) {
		return "", service.NewError("invalid_request", "invalid prompt capability or version", false)
	}
	path := filepath.Join(l.dir, capability, version+".md")
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", service.NewError("prompt_not_found", fmt.Sprintf("prompt %s/%s not found", capability, version), false)
		}
		return "", service.NewError("prompt_load_failed", "failed to load prompt", false)
	}
	prompt := strings.TrimSpace(string(content))
	if prompt == "" {
		return "", service.NewError("prompt_load_failed", "prompt is empty", false)
	}
	return prompt, nil
}

func validPromptSegment(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '_' || r == '-':
		default:
			return false
		}
	}
	return true
}

func validPromptVersion(value string) bool {
	if len(value) < 2 || len(value) > 16 || value[0] != 'v' {
		return false
	}
	for _, r := range value[1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
