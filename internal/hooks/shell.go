package hooks

import "regexp"

var varKey = regexp.MustCompile(`^[a-z0-9_]+$`)

// ValidVarKey reports whether key can name a --var: lowercase letters, digits and _.
func ValidVarKey(key string) bool {
	return varKey.MatchString(key)
}
