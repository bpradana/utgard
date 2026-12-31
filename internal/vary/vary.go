// Package vary combines response cache variants added by multiple middleware.
package vary

import "strings"

// Merge returns a single Vary header, preserving the first spelling of each field.
func Merge(existing, added string) string {
	if existing == "" && !strings.Contains(added, ",") {
		return added
	}

	var fields []string

	seen := make(map[string]bool)

	for field := range strings.SplitSeq(existing+","+added, ",") {
		field = strings.TrimSpace(field)
		if field == "*" {
			return "*"
		}

		key := strings.ToLower(field)
		if field != "" && !seen[key] {
			fields = append(fields, field)
			seen[key] = true
		}
	}

	return strings.Join(fields, ", ")
}
