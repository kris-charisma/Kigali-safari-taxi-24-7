// Package kigalisafaritaxi exposes the site's server-rendered templates and
// static assets as an embedded filesystem. Embedding keeps them available in
// environments that ship only the compiled binary, such as Vercel's Go preset.
package kigalisafaritaxi

import (
	"embed"
	"io/fs"
)

//go:embed templates static
var assets embed.FS

// TemplatesFS returns the embedded templates directory.
func TemplatesFS() fs.FS {
	sub, err := fs.Sub(assets, "templates")
	if err != nil {
		panic(err)
	}
	return sub
}

// StaticFS returns the embedded static directory.
func StaticFS() fs.FS {
	sub, err := fs.Sub(assets, "static")
	if err != nil {
		panic(err)
	}
	return sub
}
