// Package web provides embedded web assets for single-binary distribution.
//
// In production, templates and static files are served from the embedded
// filesystem compiled into the binary. In development (ENV=development),
// main.go reads from disk instead, enabling live template editing.
//
// Note: directories starting with _ (e.g. __tests__) are excluded by the
// embed directive, which is the desired behaviour — tests don't ship in the binary.
package web

import "embed"

// Assets contains all templates and static files.
// Subdirectories: templates/ and static/
//
//go:embed templates static
var Assets embed.FS
