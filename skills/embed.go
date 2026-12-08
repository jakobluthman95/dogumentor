// Package skills embeds the bundled agent skill (the dogumentor folder).
package skills

import "embed"

//go:embed dogumentor
var FS embed.FS
