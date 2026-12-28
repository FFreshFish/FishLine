package toolbox

import (
	"fmt"
	"strings"
)

// RuleMatch is a single matched rule entry returned by Rule / MRS lookup.
type RuleMatch struct {
	Source string `json:"source"` // user, ruleset:<name>, template:<route>
	Rule   string `json:"rule"`
	Route  string `json:"route"`
}

// LookupRules searches across all provided rule entries using case-insensitive
// substring matching, returning up to maxResults matches.
func LookupRules(query string, corpus []RuleMatch, maxResults int) []RuleMatch {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	if maxResults <= 0 || maxResults > 200 {
		maxResults = 60
	}
	var hits []RuleMatch
	for _, item := range corpus {
		if strings.Contains(strings.ToLower(item.Rule), q) ||
			strings.Contains(strings.ToLower(item.Source), q) ||
			strings.Contains(strings.ToLower(item.Route), q) {
			hits = append(hits, item)
			if len(hits) >= maxResults {
				break
			}
		}
	}
	return hits
}

// FormatRuleMatches formats MRS / rule lookup results cleanly.
func FormatRuleMatches(query string, hits []RuleMatch) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Query: %q (%d matches)\n", query, len(hits))
	if len(hits) == 0 {
		b.WriteString("No matching rules found in active user rules, rule sets, or templates.\n")
		return b.String()
	}
	for _, h := range hits {
		fmt.Fprintf(&b, "  [%-16s] %-42s -> %s\n", h.Source, h.Rule, h.Route)
	}
	return b.String()
}
