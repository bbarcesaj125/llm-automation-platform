package domain

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestNewRun(t *testing.T) {
	run, err := NewRun("  newsletter  ")
	if err != nil {
		t.Fatalf("NewRun returned error: %v", err)
	}
	if run.ID.Version() != 7 {
		t.Fatalf("UUID version = %d, want 7", run.ID.Version())
	}
	if run.WorkflowID != "newsletter" {
		t.Fatalf("WorkflowID = %q, want newsletter", run.WorkflowID)
	}
	if run.Status != StatusPending {
		t.Fatalf("Status = %q, want %q", run.Status, StatusPending)
	}
	if string(run.State) != "{}" {
		t.Fatalf("State = %s, want {}", run.State)
	}
	if run.CreatedAt.IsZero() || run.UpdatedAt.IsZero() {
		t.Fatal("timestamps must be set")
	}
}

func TestNewRunValidation(t *testing.T) {
	if _, err := NewRun(" "); !errors.Is(err, ErrInvalidWorkflowID) {
		t.Fatalf("error = %v, want ErrInvalidWorkflowID", err)
	}
	if _, err := NewRun(strings.Repeat("a", 129)); !errors.Is(err, ErrInvalidWorkflowID) {
		t.Fatalf("error = %v, want ErrInvalidWorkflowID", err)
	}
}

func TestStatusTransitions(t *testing.T) {
	tests := []struct {
		from    Status
		to      Status
		allowed bool
	}{
		{StatusPending, StatusRunning, true},
		{StatusPending, StatusFailed, true},
		{StatusPending, StatusCompleted, false},
		{StatusRunning, StatusCompleted, true},
		{StatusRunning, StatusFailed, true},
		{StatusRunning, StatusPending, false},
		{StatusCompleted, StatusRunning, false},
		{StatusFailed, StatusCompleted, false},
	}

	for _, test := range tests {
		if got := test.from.CanTransitionTo(test.to); got != test.allowed {
			t.Errorf("%s -> %s allowed = %v, want %v", test.from, test.to, got, test.allowed)
		}
	}
}

func TestTransitionTo(t *testing.T) {
	run := Run{Status: StatusPending}
	updated, err := run.TransitionTo(StatusRunning)
	if err != nil {
		t.Fatalf("TransitionTo returned error: %v", err)
	}
	if updated.Status != StatusRunning {
		t.Fatalf("Status = %q, want RUNNING", updated.Status)
	}
	if _, err := updated.TransitionTo(StatusPending); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("error = %v, want ErrInvalidTransition", err)
	}
}

func TestWithStatePatchReplacesTopLevelKeys(t *testing.T) {
	run := Run{
		Status: StatusRunning,
		State:  json.RawMessage(`{"articles":[1],"ranking":[1,2]}`),
	}
	updated, err := run.WithStatePatch(map[string]json.RawMessage{
		"articles": json.RawMessage(`[2,3]`),
	})
	if err != nil {
		t.Fatalf("WithStatePatch returned error: %v", err)
	}

	var state map[string]json.RawMessage
	if err := json.Unmarshal(updated.State, &state); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	if string(state["articles"]) != "[2,3]" {
		t.Fatalf("articles = %s, want [2,3]", state["articles"])
	}
	if string(state["ranking"]) != "[1,2]" {
		t.Fatalf("ranking = %s, want preserved [1,2]", state["ranking"])
	}

	repeated, err := updated.WithStatePatch(map[string]json.RawMessage{
		"articles": json.RawMessage(`[2,3]`),
	})
	if err != nil {
		t.Fatalf("repeated WithStatePatch returned error: %v", err)
	}
	if string(repeated.State) != string(updated.State) {
		t.Fatalf("repeated patch changed state: got %s want %s", repeated.State, updated.State)
	}
}

func TestWithStatePatchRejectsInvalidInput(t *testing.T) {
	run := Run{Status: StatusRunning, State: json.RawMessage(`{}`)}
	if _, err := run.WithStatePatch(map[string]json.RawMessage{}); !errors.Is(err, ErrEmptyStatePatch) {
		t.Fatalf("error = %v, want ErrEmptyStatePatch", err)
	}
	if _, err := run.WithStatePatch(map[string]json.RawMessage{" ": json.RawMessage(`1`)}); !errors.Is(err, ErrInvalidStatePatchKey) {
		t.Fatalf("error = %v, want ErrInvalidStatePatchKey", err)
	}
	terminal := Run{Status: StatusCompleted, State: json.RawMessage(`{}`)}
	if _, err := terminal.WithStatePatch(map[string]json.RawMessage{"articles": json.RawMessage(`[]`)}); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("error = %v, want ErrInvalidTransition", err)
	}
}

func TestParseStatus(t *testing.T) {
	for _, want := range []Status{StatusPending, StatusRunning, StatusCompleted, StatusFailed} {
		got, err := ParseStatus(string(want))
		if err != nil || got != want {
			t.Fatalf("ParseStatus(%q) = %q, %v", want, got, err)
		}
	}
	if _, err := ParseStatus("FETCHING"); !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("error = %v, want ErrInvalidStatus", err)
	}
}
