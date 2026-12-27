-- Initial run persistence schema.
CREATE TABLE IF NOT EXISTS runs (
    id uuid PRIMARY KEY,
    workflow_id text NOT NULL,
    status text NOT NULL CHECK (status IN ('PENDING', 'RUNNING', 'COMPLETED', 'FAILED')),
    state jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS run_idempotency_keys (
    key text PRIMARY KEY,
    run_id uuid NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    workflow_id text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
