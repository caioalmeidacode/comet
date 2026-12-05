package web

import "embed"

//go:embed app.css app.js audio.js fonts icons.js img index.html logo.js optimize.js video.js
var Files embed.FS
