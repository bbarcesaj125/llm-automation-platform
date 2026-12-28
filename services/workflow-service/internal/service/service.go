package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/bbarcesaj125/llm-automation-platform/services/workflow-service/internal/domain"
)

const maxIdempotencyKeyLength = 255

var ErrInvalidIdempotencyKey = errors.New("idempotency key must be 1-255 characters")

type Store interface {
	CreateRun(ctx context.Context, run domain.Run, idempotencyKey string) (domain.Run, error)
	GetRun(ctx context.Context, id uuid.UUID) (domain.Run, error)
	UpdateState(ctx context.Context, id uuid.UUID, patch map[string]json.RawMessage) (domain.Run, error)
	TransitionStatus(ctx context.Context, id uuid.UUID, next domain.Status) (domain.Run, error)
	LatestNewsletter(ctx context.Context) (string, error)
}

type Service struct {
	store Store
}

func New(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) CreateRun(ctx context.Context, workflowID, idempotencyKey string) (domain.Run, error) {
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if len(idempotencyKey) == 0 || len(idempotencyKey) > maxIdempotencyKeyLength {
		return domain.Run{}, ErrInvalidIdempotencyKey
	}
	run, err := domain.NewRun(workflowID)
	if err != nil {
		return domain.Run{}, err
	}
	return s.store.CreateRun(ctx, run, idempotencyKey)
}

func (s *Service) GetRun(ctx context.Context, id uuid.UUID) (domain.Run, error) {
	return s.store.GetRun(ctx, id)
}

func (s *Service) UpdateState(ctx context.Context, id uuid.UUID, patch map[string]json.RawMessage) (domain.Run, error) {
	if err := domain.ValidateStatePatch(patch); err != nil {
		return domain.Run{}, err
	}
	return s.store.UpdateState(ctx, id, patch)
}

func (s *Service) TransitionStatus(ctx context.Context, id uuid.UUID, status string) (domain.Run, error) {
	next, err := domain.ParseStatus(status)
	if err != nil {
		return domain.Run{}, err
	}
	return s.store.TransitionStatus(ctx, id, next)
}

func (s *Service) LatestNewsletter(ctx context.Context) (string, error) {
	return s.store.LatestNewsletter(ctx)
}
