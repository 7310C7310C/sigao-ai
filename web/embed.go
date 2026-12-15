// Package web embeds templates and static frontend assets.
package web

import "embed"

// FS contains templates/*.html and static/* files.
//
//go:embed templates/*.html static/*
var FS embed.FS
