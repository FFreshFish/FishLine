package toolbox

import (
	"fmt"
	"strings"
)

// RouteTraceResult describes which rule and exit group a destination matches.
type RouteTraceResult struct {
	Target   string `json:"target"`
	Matched  bool   `json:"matched"`
	Rule     string `json:"rule,omitempty"`
	Source   string `json:"source,omitempty"`
	RouteID  string `json:"routeId"`
	Route    string `json:"route"`
	Node     string `json:"node,omitempty"`
	Mode     string `json:"mode"`
	Note     string `json:"note,omitempty"`
}

// Format renders a readable route-hit diagnostic report.
func (r RouteTraceResult) Format() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Target: %s  (Mode: %s)\n", r.Target, r.Mode)
	if r.Matched {
		fmt.Fprintf(&b, "Rule:   %s\n", r.Rule)
		if r.Source != "" {
			fmt.Fprintf(&b, "Source: %s\n", r.Source)
		}
	} else {
		b.WriteString("Rule:   MATCH (default fallback)\n")
	}
	fmt.Fprintf(&b, "Route:  %s (%s)\n", r.Route, r.RouteID)
	if r.Node != "" {
		fmt.Fprintf(&b, "Exit:   %s\n", r.Node)
	}
	if r.Note != "" {
		fmt.Fprintf(&b, "Note:   %s\n", r.Note)
	}
	return b.String()
}
