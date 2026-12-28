package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bbarcesaj125/llm-automation-platform/services/workflow-service/internal/domain"
)

const selectRunColumns = `id, workflow_id, status, state, created_at, updated_at`

type Postgres struct {
	pool *pgxpool.Pool
}

func NewPostgres(pool *pgxpool.Pool) *Postgres {
	return &Postgres{pool: pool}
}

func (r *Postgres) CreateRun(ctx context.Context, run domain.Run, idempotencyKey string) (domain.Run, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Run{}, fmt.Errorf("begin create run: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO runs (id, workflow_id, status, state, created_at, updated_at)
		VALUES ($1, $2, $3, $4::jsonb, $5, $6)`,
		run.ID,
		run.WorkflowID,
		string(run.Status),
		run.State,
		run.CreatedAt,
		run.UpdatedAt,
	)
	if err != nil {
		return domain.Run{}, fmt.Errorf("insert run: %w", err)
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO run_idempotency_keys (key, run_id, workflow_id, created_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (key) DO NOTHING`,
		idempotencyKey,
		run.ID,
		run.WorkflowID,
		run.CreatedAt,
	)
	if err != nil {
		return domain.Run{}, fmt.Errorf("insert idempotency key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
			return domain.Run{}, fmt.Errorf("rollback duplicate run: %w", err)
		}
		return r.runByIdempotencyKey(ctx, idempotencyKey, run.WorkflowID)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Run{}, fmt.Errorf("commit create run: %w", err)
	}
	return run, nil
}

func (r *Postgres) runByIdempotencyKey(ctx context.Context, key, workflowID string) (domain.Run, error) {
	var runID uuid.UUID
	var existingWorkflowID string
	err := r.pool.QueryRow(ctx, `
		SELECT run_id, workflow_id
		FROM run_idempotency_keys
		WHERE key = $1`, key).Scan(&runID, &existingWorkflowID)
	if err != nil {
		return domain.Run{}, fmt.Errorf("load idempotency key: %w", err)
	}
	if existingWorkflowID != workflowID {
		return domain.Run{}, domain.ErrIdempotencyConflict
	}
	return r.GetRun(ctx, runID)
}

func (r *Postgres) GetRun(ctx context.Context, id uuid.UUID) (domain.Run, error) {
	row := r.pool.QueryRow(ctx, `SELECT `+selectRunColumns+` FROM runs WHERE id = $1`, id)
	run, err := scanRun(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Run{}, domain.ErrNotFound
		}
		return domain.Run{}, fmt.Errorf("get run: %w", err)
	}
	return run, nil
}

func (r *Postgres) UpdateState(ctx context.Context, id uuid.UUID, patch map[string]json.RawMessage) (domain.Run, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Run{}, fmt.Errorf("begin update state: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	run, err := getRunForUpdate(ctx, tx, id)
	if err != nil {
		return domain.Run{}, err
	}
	updated, err := run.WithStatePatch(patch)
	if err != nil {
		return domain.Run{}, err
	}
	_, err = tx.Exec(ctx, `
		UPDATE runs
		SET state = $2::jsonb, updated_at = $3
		WHERE id = $1`,
		updated.ID,
		updated.State,
		updated.UpdatedAt,
	)
	if err != nil {
		return domain.Run{}, fmt.Errorf("update run state: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Run{}, fmt.Errorf("commit update state: %w", err)
	}
	return updated, nil
}

func (r *Postgres) TransitionStatus(ctx context.Context, id uuid.UUID, next domain.Status) (domain.Run, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Run{}, fmt.Errorf("begin transition status: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	run, err := getRunForUpdate(ctx, tx, id)
	if err != nil {
		return domain.Run{}, err
	}
	updated, err := run.TransitionTo(next)
	if err != nil {
		return domain.Run{}, err
	}
	_, err = tx.Exec(ctx, `
		UPDATE runs
		SET status = $2, updated_at = $3
		WHERE id = $1`,
		updated.ID,
		string(updated.Status),
		updated.UpdatedAt,
	)
	if err != nil {
		return domain.Run{}, fmt.Errorf("update run status: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Run{}, fmt.Errorf("commit transition status: %w", err)
	}
	return updated, nil
}

func (r *Postgres) LatestNewsletter(ctx context.Context) (string, error) {
	var html string
	err := r.pool.QueryRow(ctx, `
		SELECT state->'newsletter'->>'html'
		FROM runs
		WHERE status = 'COMPLETED'
			AND state ? 'newsletter'
			AND (state->'newsletter'->>'html') <> ''
		ORDER BY updated_at DESC
		LIMIT 1`).Scan(&html)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", domain.ErrNotFound
		}
		return "", fmt.Errorf("get latest newsletter: %w", err)
	}
	return html, nil
}

func getRunForUpdate(ctx context.Context, tx pgx.Tx, id uuid.UUID) (domain.Run, error) {
	row := tx.QueryRow(ctx, `SELECT `+selectRunColumns+` FROM runs WHERE id = $1 FOR UPDATE`, id)
	run, err := scanRun(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Run{}, domain.ErrNotFound
		}
		return domain.Run{}, fmt.Errorf("get run for update: %w", err)
	}
	return run, nil
}

func scanRun(row pgx.Row) (domain.Run, error) {
	var run domain.Run
	var status string
	var state []byte
	if err := row.Scan(&run.ID, &run.WorkflowID, &status, &state, &run.CreatedAt, &run.UpdatedAt); err != nil {
		return domain.Run{}, err
	}
	run.Status = domain.Status(status)
	run.State = json.RawMessage(append([]byte(nil), state...))
	return run, nil
}
