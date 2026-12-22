// Package web holds the page (plain HTML, JS and CSS, no build step), its
// translations and icons, embedded into the binary.
package web

import "embed"

// FS: index.html, app.js, style.css, i18n/<lang>.json and icons/*.svg.
//
//go:embed index.html app.js style.css i18n icons
var FS embed.FS
