package data

import "embed"

// FS embeds all official ISC2 certification JSON datasets into the compiled binary.
//
//go:embed *.json
var FS embed.FS
