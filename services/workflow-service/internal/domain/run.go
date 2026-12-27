package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Status string

const (
	StatusPending   Status = "PENDING"
	StatusRunning   Status = "RUNNING"
	StatusCompleted Status = "COMPLETED"
	StatusFailed    Status = "FAILED"
)

const (
	maxWorkflowIDLength = 128
)

var (
	ErrNotFound             = errors.New("run not found")
	ErrInvalidTransition    = errors.New("invalid lifecycle transition")
	ErrIdempotencyConflict  = errors.New("idempotency key conflict")
	ErrInvalidWorkflowID    = errors.New("workflow_id must be 1-128 characters")
	ErrInvalidStatus        = errors.New("invalid run status")
	ErrEmptyStatePatch      = errors.New("state patch must be a non-empty JSON object")
	ErrInvalidStatePatchKey = errors.New("state patch keys must be non-empty")
)

type Run struct {
	ID         uuid.UUID
	WorkflowID string
	Status     Status
	State      json.RawMessage
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func NewRun(workflowID string) (Run, error) {
	workflowID = strings.TrimSpace(workflowID)
	if len(workflowID) == 0 || len(workflowID) > maxWorkflowIDLength {
		return Run{}, ErrInvalidWorkflowID
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Run{}, fmt.Errorf("generate uuidv7: %w", err)
	}
	now := time.Now().UTC()
	return Run{
		ID:         id,
		WorkflowID: workflowID,
		Status:     StatusPending,
		State:      json.RawMessage(`{}`),
		CreatedAt:  now,
		UpdatedAt:  now,
	}, nil
}

func ParseStatus(value string) (Status, error) {
	status := Status(strings.TrimSpace(value))
	switch status {
	case StatusPending, StatusRunning, StatusCompleted, StatusFailed:
		return status, nil
	default:
		return "", ErrInvalidStatus
	}
}

func (s Status) IsTerminal() bool {
	return s == StatusCompleted || s == StatusFailed
}

func (s Status) CanTransitionTo(next Status) bool {
	switch s {
	case StatusPending:
		return next == StatusRunning || next == StatusFailed
	case StatusRunning:
		return next == StatusCompleted || next == StatusFailed
	default:
		return false
	}
}

func (r Run) TransitionTo(next Status) (Run, error) {
	if !r.Status.CanTransitionTo(next) {
		return Run{}, ErrInvalidTransition
	}
	r.Status = next
	r.UpdatedAt = time.Now().UTC()
	return r, nil
}

func ValidateStatePatch(patch map[string]json.RawMessage) error {
	if len(patch) == 0 {
		return ErrEmptyStatePatch
	}
	for key := range patch {
		if strings.TrimSpace(key) == "" {
			return ErrInvalidStatePatchKey
		}
	}
	return nil
}

func (r Run) WithStatePatch(patch map[string]json.RawMessage) (Run, error) {
	if err := ValidateStatePatch(patch); err != nil {
		return Run{}, err
	}
	if r.Status.IsTerminal() {
		return Run{}, ErrInvalidTransition
	}

	state := map[string]json.RawMessage{}
	if trimmed := bytes.TrimSpace(r.State); len(trimmed) > 0 && string(trimmed) != "null" {
		if err := json.Unmarshal(trimmed, &state); err != nil {
			return Run{}, fmt.Errorf("decode run state: %w", err)
		}
		if state == nil {
			state = map[string]json.RawMessage{}
		}
	}
	for key, value := range patch {
		state[key] = value
	}
	encoded, err := json.Marshal(state)
	if err != nil {
		return Run{}, fmt.Errorf("encode run state: %w", err)
	}
	r.State = encoded
	r.UpdatedAt = time.Now().UTC()
	return r, nil
}
