package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/bbarcesaj125/llm-automation-platform/services/workflow-service/internal/domain"
)

type fakeStore struct {
	createRunFunc      func(context.Context, domain.Run, string) (domain.Run, error)
	getRunFunc         func(context.Context, uuid.UUID) (domain.Run, error)
	updateStateFunc    func(context.Context, uuid.UUID, map[string]json.RawMessage) (domain.Run, error)
	transitionFunc     func(context.Context, uuid.UUID, domain.Status) (domain.Run, error)
	latestNewsletterFn func(context.Context) (string, error)
}

func (f *fakeStore) CreateRun(ctx context.Context, run domain.Run, key string) (domain.Run, error) {
	return f.createRunFunc(ctx, run, key)
}

func (f *fakeStore) GetRun(ctx context.Context, id uuid.UUID) (domain.Run, error) {
	return f.getRunFunc(ctx, id)
}

func (f *fakeStore) UpdateState(ctx context.Context, id uuid.UUID, patch map[string]json.RawMessage) (domain.Run, error) {
	return f.updateStateFunc(ctx, id, patch)
}

func (f *fakeStore) TransitionStatus(ctx context.Context, id uuid.UUID, next domain.Status) (domain.Run, error) {
	return f.transitionFunc(ctx, id, next)
}

func (f *fakeStore) LatestNewsletter(ctx context.Context) (string, error) {
	if f.latestNewsletterFn == nil {
		return "", errors.New("unexpected LatestNewsletter call")
	}
	return f.latestNewsletterFn(ctx)
}

func TestCreateRunValidatesAndDelegates(t *testing.T) {
	var capturedRun domain.Run
	var capturedKey string
	store := &fakeStore{
		createRunFunc: func(_ context.Context, run domain.Run, key string) (domain.Run, error) {
			capturedRun = run
			capturedKey = key
			return run, nil
		},
	}
	svc := New(store)

	run, err := svc.CreateRun(context.Background(), " newsletter ", " idem-1 ")
	if err != nil {
		t.Fatalf("CreateRun returned error: %v", err)
	}
	if capturedKey != "idem-1" {
		t.Fatalf("idempotency key = %q, want idem-1", capturedKey)
	}
	if capturedRun.WorkflowID != "newsletter" || run.ID.Version() != 7 {
		t.Fatalf("unexpected run: %+v", capturedRun)
	}

	if _, err := svc.CreateRun(context.Background(), "newsletter", " "); !errors.Is(err, ErrInvalidIdempotencyKey) {
		t.Fatalf("error = %v, want ErrInvalidIdempotencyKey", err)
	}
	if _, err := svc.CreateRun(context.Background(), " ", "idem-1"); !errors.Is(err, domain.ErrInvalidWorkflowID) {
		t.Fatalf("error = %v, want ErrInvalidWorkflowID", err)
	}
}

func TestUpdateStateRejectsEmptyPatchBeforeStore(t *testing.T) {
	store := &fakeStore{}
	svc := New(store)

	if _, err := svc.UpdateState(context.Background(), uuid.New(), nil); !errors.Is(err, domain.ErrEmptyStatePatch) {
		t.Fatalf("error = %v, want ErrEmptyStatePatch", err)
	}
}

func TestTransitionStatusValidatesStatus(t *testing.T) {
	store := &fakeStore{}
	svc := New(store)

	if _, err := svc.TransitionStatus(context.Background(), uuid.New(), "FETCHING"); !errors.Is(err, domain.ErrInvalidStatus) {
		t.Fatalf("error = %v, want ErrInvalidStatus", err)
	}
}
