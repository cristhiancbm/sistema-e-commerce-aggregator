package web

import "embed"

// FS contiene los archivos estáticos de la interfaz web embebidos en el binario.
//
//go:embed index.html app.js
var FS embed.FS
