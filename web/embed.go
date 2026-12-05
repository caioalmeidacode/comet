package web

import (
	"embed"
	"io/fs"
)

//go:embed app.css app.js audio.js fonts icons.js img index.html logo.js optimize.js video.js
var raw embed.FS

var Files fs.FS = stampedFS{raw}
