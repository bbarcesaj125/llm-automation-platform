-- Initial run persistence schema.
-- Applied when workflow persistence is implemented.
CREATE TABLE IF NOT EXISTS runs (
    id uuid PRIMARY KEY,
    workflow_id text NOT NULL,
    status text NOT NULL,
    state jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
