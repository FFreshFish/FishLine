package main

import (
	"time"
)



// spent adds up the last d, with its n busiest hosts.
func (a *App) spent(d time.Duration, n int) Spent {
	u := a.mon.Usage(d, n)
	s := Spent{Range: d, Since: u.Since, ByRoute: map[string]int64{}, Unsorted: u.Missed, Blocked: u.Blocked, Failed: u.Failed}
	for g, v := range u.Groups {
		if id := a.routeOfGroup(g, "x"); id != "" {
			s.ByRoute[id] += v
		}
	}
	for _, h := range u.Hosts {
		if !namesApps() {
			h.App = ""
		}
		s.Hosts = append(s.Hosts, HostSpent{Host: h.Host, App: h.App, Route: a.routeOfGroup(h.Group, "x"), Bytes: h.Bytes})
	}
	return s
}
