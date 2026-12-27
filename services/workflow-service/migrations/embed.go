package migrations

import "embed"

// Files contains the SQL migration files for workflow-service.
//
//go:embed *.sql
var Files embed.FS
