package templates

import "embed"

// Files contains newsletter templates embedded into the service binary.
//
//go:embed newsletter.html
var Files embed.FS
