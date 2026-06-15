package engine

import (
	"regexp"
	"strings"
)

var tmplRe = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.]+)\s*\}\}`)

// Render substitutes {{user.x}} and {{var.x}} placeholders from the context.
// Unknown placeholders render as empty string.
func Render(s string, user map[string]string, vars map[string]string) string {
	return tmplRe.ReplaceAllStringFunc(s, func(m string) string {
		key := tmplRe.FindStringSubmatch(m)[1]
		switch {
		case strings.HasPrefix(key, "user."):
			return user[strings.TrimPrefix(key, "user.")]
		case strings.HasPrefix(key, "var."):
			return vars[strings.TrimPrefix(key, "var.")]
		default:
			return ""
		}
	})
}
