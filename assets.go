package main

import "embed"

// assets is the built frontend. `npm run build` in frontend/ writes it; a
// fresh clone has only the placeholder index.html, and the app says so.
//
//go:embed all:frontend/dist
var assets embed.FS
