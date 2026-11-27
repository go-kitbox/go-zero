package gormgen

import (
	"fmt"
	"regexp"
	"strings"
)

// CompilePatterns compiles the regular expressions of a table selection.
// Each pattern is matched against the whole table name, so that "user" matches
// the table user but not user_order.
func CompilePatterns(name string, patterns []string) ([]*regexp.Regexp, error) {
	compiled := make([]*regexp.Regexp, 0, len(patterns))
	for _, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}

		re, err := regexp.Compile("^(?:" + pattern + ")$")
		if err != nil {
			return nil, fmt.Errorf("%s: invalid regular expression %q: %w", name, pattern, err)
		}
		compiled = append(compiled, re)
	}
	return compiled, nil
}

// FilterTables returns the tables of all that match one of include, all of them
// when include is empty, and none of exclude.
func FilterTables(all []string, include, exclude []*regexp.Regexp) []string {
	matches := func(patterns []*regexp.Regexp, table string) bool {
		for _, re := range patterns {
			if re.MatchString(table) {
				return true
			}
		}
		return false
	}

	filtered := make([]string, 0, len(all))
	for _, table := range all {
		if len(include) > 0 && !matches(include, table) {
			continue
		}
		if matches(exclude, table) {
			continue
		}
		filtered = append(filtered, table)
	}
	return filtered
}
