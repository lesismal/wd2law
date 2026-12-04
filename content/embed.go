// Package content embeds wd2law's skills, commands and templates.
package content

import "embed"

// FS holds skills/, commands/ and templates/.
//
//go:embed all:skills all:commands templates
var FS embed.FS
