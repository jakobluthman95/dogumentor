// Package guidefiles embeds the user guides in this folder.
package guidefiles

import "embed"

//go:embed *.md
var FS embed.FS
