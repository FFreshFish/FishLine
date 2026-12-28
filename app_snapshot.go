package main

// Extracted from app.go (lines 3119-4141) during FishLine architecture modularization.

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/FFreshFish/FishLine/internal/core"
	"github.com/FFreshFish/FishLine/internal/geo"
	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/locate"
	"github.com/FFreshFish/FishLine/internal/mihomo"
	"github.com/FFreshFish/FishLine/internal/monitor"
	"github.com/FFreshFish/FishLine/internal/provider"
	"github.com/FFreshFish/FishLine/internal/routes"
	"github.com/FFreshFish/FishLine/internal/settings"
	"github.com/FFreshFish/FishLine/internal/speed"
)

// ---- Activity ----

// routeOfGroup maps a mihomo group name (or DIRECT, REJECT) to a route id.
func (a *App) routeOfGroup(group, rule string) string {
	for _, r := range a.routes() {
		if (!r.Direct || r.OwnExit() || r.Follows()) && (group == routes.Group(r) || routes.Internal(r, group)) {
			return r.ID
		}
	}
	if group == "REJECT" { // a route's empty range shows as the route's group
		return routes.Reject
	}
	if im := a.belowNow(); im != nil && group != "" {
		if _, ok := im.GroupOf(group); ok {
			return routes.Default // the config below took it: no rule of fishline's did
		}
	}
	if group != "DIRECT" {
		return ""
	}
	if rule == "Match" { // what no rule matched, when the default route goes direct
		if d := a.route(routes.Default); d.Policy.Direct || d.Below != "" {
			return routes.Default
		}
		return ""
	}
	if rule != "" {
		for _, r := range a.routes() {
			if r.Direct && !r.Reject && r.ID != routes.Default && !r.OwnExit() {
				return r.ID
			}
		}
	}
	return ""
}

// display is a node's name without FishLine's provider marker.
func display(node string) string {
	if i := strings.Index(node, core.NodeSep); i >= 0 {
		return node[:i]
	}
	return node
}

// label is what people read for a node: its own name, but a node that is
// all of a pasted link provider goes by the provider's name. That name was
// taken from the link's #fragment, so renaming the provider renames the node
// for people; mihomo keeps the node's name, and with it the choices made.
// Either goes without the characters providers hide in a name, so that a
// name is found by what it reads as, and without its flag emoji, which the
// interface draws before the name itself (geo.Label).
// provNodes is the providers' nodes, as a.provNodes.
func (a *App) label(provNodes map[string][]string, node string) string {
	id := providerOf(node)
	if len(provNodes[id]) == 1 {
		if p, ok := a.providers.Get(id); ok && (p.Kind == provider.Link || p.Kind == provider.Composite) {
			return geo.Label(p.Name)
		}
	}
	return geo.Label(display(node))
}

// display is a node's label; not with a.mu held.
func (a *App) display(node string) string {
	a.mu.Lock()
	pn := a.provNodes
	a.mu.Unlock()
	return a.label(pn, node)
}

// nodeShown is a node as the news line names it: "[Provider]Node" when the
// app has more than one provider, the node alone otherwise, both names read as
// the node list reads them. A node a name leaves nothing of still reads as
// something.
func (a *App) nodeShown(provNodes map[string][]string, node string) string {
	shown := a.label(provNodes, node) // as NodeView.Display is made
	if shown == "" {
		shown = "…"
	}
	id := providerOf(node)
	if id == "" || !severalProviders(provNodes) {
		return shown
	}
	p, ok := a.providers.Get(id)
	if !ok {
		return shown // the provider is gone: the node alone is truer than a bare id
	}
	name := geo.Label(p.Name)
	if name == "" || name == shown {
		return shown // a link provider's only node already goes by its name
	}
	return "[" + name + "]" + shown
}

// severalProviders says whether naming a node's provider adds anything: with
// one provider, its name is the same on every line.
func severalProviders(provNodes map[string][]string) bool {
	seen := 0
	for _, nodes := range provNodes {
		if len(nodes) > 0 {
			seen++
			if seen > 1 {
				return true
			}
		}
	}
	return false
}

func providerOf(node string) string {
	if i := strings.Index(node, core.NodeSep); i >= 0 {
		return node[i+len(core.NodeSep):]
	}
	return ""
}

// groupTitle is a chain's step as the interface shows it: a route's group
// by the route's title, anything else (a node, DIRECT) as it is.
func (a *App) groupTitle(name string) string {
	for _, r := range a.routes() {
		switch name {
		case routes.Group(r):
			return routes.Title(r)
		case routes.Auto(r):
			return routes.Title(r) + i18n.T("·自动", " · Auto")
		case routes.Backup(r):
			return routes.Title(r) + i18n.T("·备用", " · Backup")
		}
	}
	return name
}

func (a *App) isBackupStep(name string) bool {
	for _, r := range a.routes() {
		if strings.HasPrefix(name, routes.Backup(r)+"·") {
			return true
		}
	}
	return false
}

func (a *App) convConn(c monitor.Conn) Conn {
	group := ""
	if len(c.Chains) > 0 {
		group = c.Chains[len(c.Chains)-1]
	}
	v := Conn{
		ID: c.ID, App: c.App, Process: c.Process, Host: c.Host, IP: c.IP, Port: c.Port, Network: c.Network,
		Rule: c.Rule, Payload: c.Payload, Route: a.routeOfGroup(group, c.Rule),
		Down: c.Down, Up: c.Up, DownRate: c.DownRate, UpRate: c.UpRate, Start: c.Start, End: c.End,
		Status: c.Status, Error: c.Error, Source: c.Source,
	}
	if !namesApps() {
		v.App, v.Process = "", ""
	}
	for i := len(c.Chains) - 1; i >= 0; i-- {
		if a.isBackupStep(c.Chains[i]) {
			continue // one node's own group: says nothing the node doesn't
		}
		v.Chain = append(v.Chain, a.groupTitle(a.display(c.Chains[i])))
	}
	if c.Status == "blocked" {
		// The group it was refused for, by the group's own rule.
		v.Node, v.Why = "", c.Why
		if v.Route = c.Route; v.Route == "" {
			v.Route = routes.Reject
		}
		v.Rule, v.Payload = core.OwnRule(c.Why, c.Rule, c.Payload)
		v.Chain = []string{routes.Title(a.route(v.Route))}
		return v
	}
	v.Node, v.ExitUnknown = a.exitOf(c.Chains, v.Route, c.Status == "failed")
	return v
}

// exitOf is where a connection of route left, by the core's chain of it,
// the exit first: the node as shown, "" for direct. All the core says of a
// failed dial is what the rule pointed at. Where that is a group, the node
// it tried isn't told, nor whether there was one: unknown, unless the route
// goes direct.
func (a *App) exitOf(chains []string, route string, failed bool) (node string, unknown bool) {
	if len(chains) == 0 || len(chains) == 1 && chains[0] == "DIRECT" {
		return "", false
	}
	if failed && len(chains) == 1 {
		a.mu.Lock()
		p, ok := a.proxies[chains[0]]
		a.mu.Unlock()
		if !ok || len(p.All) > 0 {
			return "", !a.route(route).Direct
		}
	}
	return a.display(chains[0]), false
}

func (a *App) connections() []Conn {
	src := a.mon.Conns()
	out := make([]Conn, 0, len(src))
	for _, c := range src {
		out = append(out, a.convConn(c))
	}
	return out
}

func (a *App) closeConns(ids []string) error {
	c, err := a.core.Client()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var errs []error
	for _, id := range ids {
		if err := c.CloseConnection(ctx, id); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (a *App) logs(after int64) []LogLine {
	src := a.mon.Logs(after)
	out := make([]LogLine, len(src))
	for i, l := range src {
		out[i] = LogLine{Seq: l.Seq, Time: l.Time, Level: l.Level, Text: l.Text, Route: l.Route, Why: l.Why}
	}
	return out
}

// ---- Tick ----

func (a *App) onTick() {
	t := a.buildTick()
	a.mu.Lock()
	a.lastTick = t
	a.mu.Unlock()
	if u := a.uiRef(); u != nil {
		u.setTick(t)
	}
	a.trayTick()
}

func (a *App) tick() Tick {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastTick
}

func (a *App) buildTick() Tick {
	n := a.mon.Now()
	_, failed := a.mon.Dials(10 * time.Minute)
	t := Tick{Down: n.Down, Up: n.Up, Memory: n.Memory, ByRoute: map[string]int64{}, Active: n.Active,
		TodayDown: n.TodayDown, TodayUp: n.TodayUp, MonthDown: n.MonthDown, Apps: []AppRate{}, Events: []Event{},
		// Only "always" asks the core to look every connection up.
		AppsUnknown: namesApps() && n.Unnamed && a.settings.Get().FindProcess == "always",
		Failed:      failed}
	for g, v := range n.ByGroup {
		// A DIRECT group can be the direct route or the default's DIRECT; count it as direct.
		id := a.routeOfGroup(g, "x")
		if id != "" {
			t.ByRoute[id] += v
		}
	}
	// Today's share per route: the bytes since the last tick, as the
	// monitor counted them, however long ago that was.
	today := time.Now()
	day := today.Format("2006-01-02")
	t.Blocked, _ = a.mon.Dials(today.Sub(time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())))
	a.mu.Lock()
	if a.shareDay != day {
		a.shareDay, a.routeBytes = day, map[string]int64{}
	}
	for g, v := range n.GroupBytes {
		if d := v - a.groupSeen[g]; d > 0 {
			if id := a.routeOfGroup(g, "x"); id != "" {
				a.routeBytes[id] += d
			}
		}
	}
	a.groupSeen = n.GroupBytes
	a.mu.Unlock()

	// Each app's busiest connection names its host: the fastest, the
	// oldest of equals, so that it holds still from one tick to the next.
	type top struct {
		rate  int64
		start time.Time
		id    string
	}
	type appIn struct{ app, route string } // route "" for all of them
	apps := map[appIn]*AppRate{}
	best := map[appIn]top{}
	t.Routes = map[string]RouteTick{}
	count := func(k appIn, c monitor.Rate, route string) {
		r := apps[k]
		if r == nil {
			r = &AppRate{App: c.App}
			apps[k] = r
		}
		r.Down += c.DownRate
		r.Up += c.UpRate
		r.Conns++
		b, seen := best[k]
		if !seen || c.DownRate > b.rate || c.DownRate == b.rate &&
			(c.Start.Before(b.start) || c.Start.Equal(b.start) && c.ID > b.id) {
			best[k] = top{c.DownRate, c.Start, c.ID}
			if r.Host, r.Route = c.Host, route; r.Host == r.App {
				r.Host = "" // a site's own name, said already
			}
		}
	}
	// A group's route is the same for each of its connections: worked out
	// once a tick, as there may be hundreds.
	type way struct{ group, rule string }
	ways := map[way]string{}
	routeOf := func(group, rule string) string {
		w := way{group, rule}
		id, known := ways[w]
		if !known {
			id = a.routeOfGroup(group, rule)
			ways[w] = id
		}
		return id
	}
	for _, c := range a.mon.Rates() {
		c.App = tickApp(c.App, c.Host)
		route := routeOf(c.Group, c.Rule)
		count(appIn{app: c.App}, c, route)
		if route != "" {
			count(appIn{c.App, route}, c, route)
			rt := t.Routes[route]
			rt.Conns++
			rt.Up += c.UpRate
			t.Routes[route] = rt
		}
	}
	for k, r := range apps {
		if k.route == "" {
			t.Apps = append(t.Apps, *r)
			continue
		}
		rt := t.Routes[k.route]
		rt.Apps = append(rt.Apps, *r)
		t.Routes[k.route] = rt
	}
	t.Apps = topApps(t.Apps)
	for id, rt := range t.Routes {
		rt.Apps = topApps(rt.Apps)
		t.Routes[id] = rt
	}
	all := a.mon.Events(0)
	t.Notes = a.notes(all, routeOf)
	for _, e := range all {
		if !e.Failed || time.Since(e.Time) > 10*time.Minute {
			continue
		}
		if id := routeOf(lastOf(e.Chains), "x"); id != "" {
			rt := t.Routes[id]
			rt.Failed++
			t.Routes[id] = rt
		}
	}
	for _, e := range all[:min(len(all), 30)] {
		ev := Event{Time: e.Time, Text: eventWords(e.App, e.Host), Route: routeOf(lastOf(e.Chains), "x"), Failed: e.Failed}
		ev.Node, ev.ExitUnknown = a.exitOf(e.Chains, ev.Route, e.Failed)
		t.Events = append(t.Events, ev)
	}
	return t
}

// tickApp is what a tick counts app's connection to host under: the app,
// or the site where no app is known.
func tickApp(app, host string) string {
	if namesApps() {
		return app
	}
	return routes.Site(host)
}

// eventWords says that app connected to host.
func eventWords(app, host string) string {
	if namesApps() {
		return app + " → " + host
	}
	return host
}

// topApps are the busiest of apps, in order, the same ones each time for
// the same rates.
func topApps(apps []AppRate) []AppRate {
	sort.Slice(apps, func(i, j int) bool {
		x, y := apps[i], apps[j]
		switch {
		case x.Down != y.Down:
			return x.Down > y.Down
		case x.Conns != y.Conns:
			return x.Conns > y.Conns
		}
		return x.App < y.App
	})
	return apps[:min(len(apps), 8)]
}

// ---- Snapshot ----

// emit sends the snapshot when it changed, at most every 100 ms.
func (a *App) emit() {
	a.mu.Lock()
	if a.emitQueued {
		a.mu.Unlock()
		return
	}
	a.emitQueued = true
	a.mu.Unlock()
	time.AfterFunc(100*time.Millisecond, func() {
		a.mu.Lock()
		a.emitQueued = false
		shown := a.ui != nil || a.tray != nil
		a.mu.Unlock()
		if !shown {
			// `fishline daemon`: what asks for a snapshot there makes its own.
			a.views.rest()
			return
		}
		s := a.snapshot()
		// The nodes are the same list while they are the same. The rest is
		// encoded straight into the hash: json.Marshal would copy it into a
		// new slice each time, every 2 s (#407).
		rest := s
		rest.Nodes = nil
		hw := sha256.New()
		_ = json.NewEncoder(hw).Encode(rest)
		var h [sha256.Size]byte
		hw.Sum(h[:0])
		a.mu.Lock()
		same := h == a.lastHash && sameSlice(s.Nodes, a.lastNodes)
		a.lastHash, a.lastNodes = h, s.Nodes
		a.mu.Unlock()
		if !same {
			if u := a.uiRef(); u != nil {
				u.setSnapshot(s)
			}
			a.refreshTray(s)
			platformShown(a, s)
		}
	})
}

// emitAgain sends the snapshot though it is the same: the skin it names is
// drawn anew, as when its pack is updated, and what is drawn outside the
// windows, iOS's widgets, follows the snapshot (platformShown).
func (a *App) emitAgain() {
	a.mu.Lock()
	a.lastHash = [sha256.Size]byte{}
	a.mu.Unlock()
	a.emit()
}

func (a *App) snapshot() Snapshot {
	s := a.settings.Get()
	cs := a.core.Status()
	a.mu.Lock()
	sys, proxyErr, px, provNodes, you := a.sys, a.proxyErr, a.proxies, a.provNodes, a.you
	note := a.switched // taken with px: a refresh may record a newer switch
	pings, bandwidth, picks := a.pings, a.bandwidth, a.picks
	openAtLogin, loginAdmin := a.openAtLogin, a.loginNeedsAdmin
	gwp, gwErr := a.gwProbe, a.gwErr
	pending := make([]string, 0, len(a.pending))
	for k := range a.pending {
		pending = append(pending, k)
	}
	locating := copyMap(a.locating)
	routeBytes := copyMap(a.routeBytes)
	a.mu.Unlock()
	slices.Sort(pending)

	on := a.takeoverOn(s)
	// After the lock: a node's name is read through the interface's own rules,
	// and the note is dropped here once it no longer tells what happens.
	sw := a.switchFor(note, px, provNodes, cs, s, on)
	snap := Snapshot{
		Update: a.updateView(), UpdateInfo: a.updateInfo(),
		Mode: s.Mode, Pending: pending, Version: mygo.App.Version(), RuleCount: a.ruleCount(s),
		Settings: s, ConfigPath: a.core.ConfigPath(), OpenAtLogin: openAtLogin, LoginNeedsAdmin: loginAdmin, ClashLinks: a.clash.view(), RuleSets: a.ruleSetViews(s), Packs: a.packViews(s),
		ControllerTCP: a.core.TCPAddr(),
		CanUndoImport: a.canUndoImport(),
		Core:          Core{State: string(cs.State), Version: cs.Version, Memory: a.mon.Now().Memory, Error: cs.Error},
		Routes:        []RouteView{},
		Providers:     []ProviderView{},
		Processing:    a.processingView(s, on), Manager: a.wareView(managerProduct), AppleTV: a.wareView(tvProduct),
	}

	// Takeover, as it really is.
	livePort := a.effectiveMixedPort(s)
	tk := Takeover{On: on, Port: livePort, Lan: s.AllowLan, Bypass: s.Bypass}
	written := osProxy.written()
	if !written.Empty() {
		tk.Written = &written
	}
	tk.System = Entry{Wanted: s.SystemProxy, Status: "off"}
	if on && s.SystemProxy {
		switch {
		case sys.Ours:
			// A takeover that works, with less than was asked: say so.
			tk.System.Status, tk.System.Detail = "on", written.Note()
		case proxyErr != "": // fishline's own failure, whatever the system has
			tk.System.Status, tk.System.Detail = "error", proxyErr
		case sys.On:
			tk.System.Status, tk.System.Detail = "hijacked", fmt.Sprintf(i18n.T("现在指向 %s:%d", "Now points at %s:%d"), sys.Host, sys.Port)
		default:
			tk.System.Status, tk.System.Detail = "hijacked", i18n.T("系统代理被关掉了", "The system proxy was turned off")
		}
	}
	guard := a.guarding(s)
	fault := ""
	if f := a.tunFault.Load(); f != nil {
		fault = *f
	}
	tk.Tun = tunEntry(s.Tun, on, osTun.installed(a.tunBin), fault, cs.State)
	tk.Tun.Asking = a.tunAsking.Load()
	if tk.Tun.Status == "on" {
		// The setting is not the device: a core that could not bring it up
		// goes on without it.
		if why := a.tunDown(cs); why != "" {
			tk.Tun.Status, tk.Tun.Detail = "error", why
		} else {
			// TUN is on, and may still not be where the system's lookups go,
			// or the firewall may drop what its stack hands back.
			tk.Tun.Detail = tunDNSDetail(a.tunDNSState(cs))
			if tk.Tun.Detail == "" {
				tk.Tun.Detail = tunStackDetail(s.TunStack, a.tunFirewall.Load())
			}
		}
	}
	// The exit lock, as it really holds: by TUN while that carries traffic,
	// by the system proxy otherwise, and not at all when neither brings
	// the locked groups' traffic to the core.
	held := a.proxyWanted(s) && sys.Ours || on && s.Tun && !a.tunLost(s, cs) || portsHold(s)
	tk.Lock = containerLock(lockEntry(locks(s), guard, a.lockFallback(s, cs), held, proxyErr))
	if s.AllowLan {
		tk.LanAddr = lanAddr(livePort)
	}
	tk.Gateway = gatewayView(s, on, tk.Tun.Status, a.gw.System().Ready(), a.gw.Awake(), gwp, gwErr)
	tk.Gateway.Auto = a.autoView(s, tk.Gateway.Status == "on")
	if s.Gateway {
		snap.Devices = a.withRoutes(a.devs.view(a.mon.Conns()), s) // app_gateway_devices.go
	}
	snap.Takeover = tk
	snap.Dev = a.devReport(s, tk.Tun.Status == "on")
	snap.Tools = a.toolsView()
	snap.Sources = a.sourcesView()

	// Nodes, in their providers' order.
	in := a.nodeInputs(nodeInputs{px: px, provNodes: provNodes, pings: pings, bandwidth: bandwidth, locating: locating}, s)
	stale, now := in.stale, in.at
	snap.Nodes = a.nodesNow(in)

	// Routes.
	im := a.importedNow()
	snap.Imported = a.importedView(s, im, px, provNodes)
	below := a.belowNow()
	snap.Below = a.importedView(s, below, px, provNodes)
	if below == nil {
		snap.Settings.Routing.Below = "" // its provider is off, or can't be read: shown as it routes (App.routes)
	}
	var total int64
	for _, v := range routeBytes {
		total += v
	}
	for _, r := range a.routes() {
		if r.ID == routes.Default && r.Policy.Direct && s.Mode == "global" {
			r.Direct = false // global mode has no rules to miss: it goes by the nodes
		}
		rv := RouteView{ID: r.ID, Name: routes.Title(r), Color: r.Color, Summary: routes.Describe(r), Rules: len(r.Rules), Direct: r.Direct, Reject: r.Reject}
		if r.ID == routes.Default {
			rv.Rules = 1
		}
		for _, u := range s.Rules {
			if u.Route == r.ID && im == nil { // the user's rules are paused under an imported config
				rv.Mine++
			}
		}
		rv.Rules += rv.Mine
		if below != nil && r.Below != "" {
			d := below.Routes()[0] // where the config sends the rest
			r.Direct = d.Direct
			rv.Direct, rv.Reject, rv.Rules = d.Direct, d.Reject, len(below.Rules)
			if _, ok := below.GroupOf(d.Name); ok {
				rv.Group = d.Name
			}
		}
		if im != nil {
			rv.Group = routes.Group(r)
		} else if r.Locked {
			rv.Locked, rv.Refused, rv.Unheld = true, guard && held, !held
		}
		if rv.Group != "" && !r.Direct {
			rv.Ends = endsOf(cmp.Or(im, below), px, rv.Group, s.Mode)
		}
		if !r.Direct {
			rv.Policy, rv.Auto = r.Policy, r.Policy.Mode == routes.ModeAuto && !r.Follows()
			rv.Node = a.listedNode(nodeNow(px, r, cs), provNodes)
			if rv.Node == "DIRECT" {
				rv.Node = ""
			}
			rv.Targets = a.targetsOf(s, r)
			var through mihomo.Proxy // sites are timed through a node of a provider only
			if providerOf(rv.Node) != "" {
				through = px[rv.Node]
			}
			rv.Main, rv.Sites = rv.Targets[0], siteViews(&a.refused, rv.Targets[1:], rv.Node, through, stale, now)
			if r.Policy.ByDownload() {
				pk, ok := picks[r.ID]
				d := &DownloadPickView{Node: pk.Node, Mbps: float64(pk.Bps) / 1e6, At: pk.At, Next: now}
				if ok {
					d.Next = pk.At.Add(time.Duration(r.Policy.DownloadEvery) * time.Hour)
				}
				if d.Node != "" {
					d.Node = a.listedNode(d.Node, provNodes)
				}
				rv.Download = d
			}
			if !r.Follows() { // the default route's own says why
				rv.Broken = brokenWhy(r.Policy, snap.Nodes, r.ID)
			}
			if r.Below != "" {
				rv.Auto, rv.Broken = false, "" // the config chooses, not a strategy
			}
			if rv.Broken == "" && rv.Locked && noneAlive(snap.Nodes, r.ID) {
				rv.Broken = "all" // the lock leaves it REJECT where another group would go direct
			}
		}
		if total > 0 {
			rv.Share = float64(routeBytes[r.ID]) / float64(total)
		}
		snap.Routes = append(snap.Routes, rv)
	}
	// What the rest fall through to is listed after them.
	if i := slices.IndexFunc(snap.Routes, func(r RouteView) bool { return r.ID == routes.Default }); i >= 0 {
		last := snap.Routes[i]
		snap.Routes = append(slices.Delete(snap.Routes, i, i+1), last)
	}

	// Exit and the user's place.
	if def := a.route(routes.Default); !def.Direct || def.Policy.Direct && s.Mode == "global" {
		if n := a.listedNode(nodeNow(px, def, cs), provNodes); n != "" && n != "DIRECT" {
			snap.Exit = &Exit{Node: n, Where: a.whereIs(&in, n)}
		}
	}
	if you != nil {
		l := located(*you)
		snap.You = &l
	}

	// Providers.
	for _, p := range a.providers.List() {
		v := a.providerView(p)
		v.Nodes = len(provNodes[p.ID])
		v.NamesUnresolved = namesUnresolved(snap.Nodes, p.ID)
		v.DNSSilent = v.NamesUnresolved && a.dnsSilent(snap.Nodes, p.ID)
		snap.Providers = append(snap.Providers, v)
	}

	// The one light, and the news line.
	var all []*Issue
	snap.State, all = a.judgeAll(on, s, cs, tk, snap, sw)
	if len(all) > 0 {
		snap.Issue, snap.More = all[0], all[1:]
	}
	return snap
}

// switchSay is a switch as the news line says it: the names shown, not the
// core's.
type switchSay struct {
	title, from, to string
}

// switchFor is the switch, if the news line should still say it: nil once its
// time is up, the route is on another node, its group was pinned by hand, the
// node it left answers again, or traffic is not being taken over. The names
// are made here rather than where the note is recorded, which runs under a.mu.
// switchFor renders n, or nothing when it no longer tells what happens. n is
// read together with px, so both describe the same moment: a refresh that
// records a newer switch while a snapshot is being built would otherwise be
// judged against the nodes of the snapshot before it, and dropped as stale.
func (a *App) switchFor(n *switchNote, px map[string]mihomo.Proxy, provNodes map[string][]string, cs core.Status, s settings.Settings, on bool) *switchSay {
	if n == nil {
		return nil
	}
	note := *n // the fields are written once, before the note is published
	if !judgedOn(on) || cs.State != core.Running || switchExpired(&note, time.Now()) || a.switchStale(&note, px, s) {
		a.dropSwitch(n)
		return nil
	}
	return &switchSay{
		title: routes.Title(a.route(note.route)),
		from:  a.nodeShown(provNodes, note.from),
		to:    a.nodeShown(provNodes, note.to),
	}
}

// dropSwitch forgets n, unless a newer switch replaced it meanwhile.
func (a *App) dropSwitch(n *switchNote) {
	a.mu.Lock()
	if a.switched == n {
		a.switched = nil
	}
	a.mu.Unlock()
}

func switchExpired(n *switchNote, now time.Time) bool { return now.Sub(n.at) >= switchShow }

// switchStale says whether the note no longer tells what happens: the route is
// on another node, its group was given a node by hand, or the node it left
// answers again. The group check mirrors noticeSwitches'.
func (a *App) switchStale(n *switchNote, px map[string]mihomo.Proxy, s settings.Settings) bool {
	r := a.route(n.route)
	if r.ID == "" || r.Direct {
		return true
	}
	g, ok := px[routes.Group(r)]
	if !ok || (g.Now != routes.Auto(r) && g.Now != routes.Backup(r)) {
		return true // a fixed pick, or another strategy: the user chose
	}
	if currentNode(px, r) != n.to {
		return true // the group moved again
	}
	if targets := s.TargetsOf(r.ID); len(targets) > 0 {
		if h, ok := speed.Last(px[n.from].HistoryOf(targets[0].URL), speed.StaleAfter(s.HealthInterval, s.URLTestInterval), time.Now()); ok && h.Delay > 0 {
			return true // the node it left works again
		}
	}
	return false
}

func (a *App) judge(on bool, s settings.Settings, cs core.Status, tk Takeover, snap Snapshot, sw *switchSay) (State, *Issue) {
	st, all := a.judgeAll(on, s, cs, tk, snap, sw)
	if len(all) == 0 {
		return st, nil
	}
	return st, all[0]
}

// judgeAll is the light and every issue, most important first: the first
// sets the light and is the news line, as judge gives it; the rest are what
// the title bar's light lists when pressed. A core that isn't running, or
// can't open its port, is the one issue: nothing after it can be judged.
func (a *App) judgeAll(on bool, s settings.Settings, cs core.Status, tk Takeover, snap Snapshot, sw *switchSay) (State, []*Issue) {
	if !judgedOn(on) { // a container's ports are always on: app_container_status.go
		return StateOff, nil
	}
	if cs.State == core.Failed {
		return StateError, []*Issue{{Level: "error", Text: i18n.T("内核未运行", "The core isn't running"), Detail: firstLine(cs.Error)}}
	}
	if cs.State == core.Running && cs.Error != "" {
		return StateError, []*Issue{{Level: "error", Text: i18n.T("代理端口打不开", "The proxy port can't be opened"), Detail: firstLine(cs.Error)}}
	}
	st := StateOK
	var all []*Issue
	add := func(s State, is *Issue) {
		if len(all) == 0 {
			st = s
		}
		all = append(all, is)
	}
	if tk.System.Status == "error" {
		is := &Issue{Level: "error", Text: i18n.T("没能接管系统代理", "Couldn't take over the system proxy"), Detail: tk.System.Detail, Action: "retake", Label: i18n.T("重新接管", "Take over again")}
		if a.proxyAdmin.Load() {
			offerAuthorization(is)
		}
		add(StateError, is)
	}
	if tk.System.Status == "hijacked" {
		add(StateError, &Issue{Level: "error", Text: i18n.T("系统代理被其他程序改掉了", "Another program changed the system proxy"), Detail: i18n.T("网页流量现在没有经过 FishLine。", "Web traffic isn't going through FishLine now."), Action: "retake", Label: i18n.T("重新接管", "Take over again")})
	}
	if is := lockIssue(tk.Lock); is != nil {
		if is.Level == "error" {
			add(StateError, is)
		} else {
			is.Short = tunShort()
			add(StateDegraded, is)
		}
	}
	if tk.Tun.Wanted && tk.Tun.Status == "error" && a.tunDown(cs) != "" {
		add(StateDegraded, &Issue{Level: "warn", Short: tunShort(), Text: i18n.T("TUN 没有生效", "TUN isn't working"), Detail: tk.Tun.Detail})
	}
	if g := tk.Gateway; g.Status == "error" {
		add(StateDegraded, &Issue{Level: "warn", Short: i18n.T("网关未生效", "Gateway off"), Text: i18n.T("网关模式没有生效", "Gateway mode isn't working"), Detail: g.Detail})
	}
	noNodes := false
	if names := lockedNames(snap.Routes); len(snap.Nodes) == 0 && (s.Mode != "direct" || names != "") {
		is := &Issue{Level: "warn", Short: i18n.T("没有节点", "No nodes"), Text: i18n.T("还没有节点，流量正在直连", "No nodes yet; traffic is going direct"), Action: "providers", Label: i18n.T("添加提供商", "Add Provider")}
		if names != "" {
			// Not all of it: what the lock holds has nowhere to go.
			is.Detail = fmt.Sprintf(i18n.T("出口锁定正在拦下 %s 的连接，不会改走直连。添加节点，或解除出口锁定。", "The exit lock is refusing %s's connections rather than sending them direct. Add nodes, or unlock."), names)
		}
		add(StateDegraded, is)
		// Every group is down for want of nodes: that is the one issue
		// about the groups, and the switches and tests below need nodes.
		noNodes = true
	}
	// A plan that has ended is why its nodes are down: said before the
	// groups and switches that follow from it.
	if is := a.renewIssue(snap.Providers, provider.Expired, provider.Spent); is != nil {
		add(StateDegraded, is)
	}
	if sw != nil && !noNodes {
		add(StateDegraded, &Issue{Level: "warn", Short: i18n.T("已换节点", "Node switched"), Text: fmt.Sprintf(i18n.T("%s：%s 不可用，已换到 %s", "%s: %s is down, switched to %s"), sw.title, sw.from, sw.to), Action: "activity", Label: i18n.T("查看", "View")})
	}
	var broken []RouteView
	for _, r := range snap.Routes {
		// A locked group goes by its own node in every mode.
		if r.Broken != "" && !noNodes && (s.Mode == "rule" || r.ID == routes.Default || r.Locked) {
			broken = append(broken, r)
		}
	}
	// What the lock refuses outright is said before what merely can't connect.
	slices.SortStableFunc(broken, func(x, y RouteView) int {
		switch {
		case x.Locked == y.Locked:
			return 0
		case x.Locked:
			return -1
		}
		return 1
	})
	// The first says how many more there are, for where it is said alone
	// (the tray, the panel); each has its own way to fix it after it.
	for i, r := range broken {
		also := 0
		if i == 0 {
			also = len(broken) - 1
		}
		is := a.brokenIssue(r, snap.Nodes, also)
		is.Short = i18n.T("节点不通", "Node down")
		if r.Locked {
			is.Short = i18n.T("锁定拦截中", "Lock refusing")
		}
		add(StateDegraded, is)
	}
	now := time.Now()
	// One failed test is said: the first, as the light went by before.
speed:
	for _, r := range snap.Routes {
		if noNodes || r.Direct || r.Node == "" || slices.ContainsFunc(broken, func(b RouteView) bool { return b.ID == r.ID }) {
			continue
		}
		tested := r.Node
		if g, ok := importedIn(snap.Config(), r); ok && g.TestURL != "" {
			a.mu.Lock()
			tested = memberName(a.proxies, routingSource(s), tested)
			a.mu.Unlock()
		}
		for _, n := range snap.Nodes {
			if n = n.On(r.ID); n.Name == r.Node && n.Tested && n.Delay == 0 && (s.Mode == "rule" || r.ID == routes.Default) && a.failureSure(tested, r.Main.URL, now) {
				text := fmt.Sprintf(i18n.T("%s：%s 测速失败", "%s: %s failed the speed test"), r.Name, n.Display)
				detail := fmt.Sprintf(i18n.T("经 %s 连不上 %s，马上重测也没连上。其他网站可能还能打开；换一个节点，或者等下一轮测速。", "%s couldn't reach %s, and an immediate retest didn't either. Other sites may still open; pick another node, or wait for the next test."), n.Display, r.Main.Name)
				if n.Refused { // the node works, and the route's main site won't have it
					text = fmt.Sprintf(i18n.T("%s：%s 被 %s 拒绝", "%s: %s is refused by %s"), r.Name, n.Display, r.Main.Name)
					detail = fmt.Sprintf(i18n.T("节点能连上，但 %s 不接受从它来的访问。换一个节点，%s 才能用。", "The node connects, but %s turns its traffic away. Pick another node to use %s."), r.Main.Name, r.Main.Name)
				}
				short := i18n.T("节点不通", "Node down")
				if n.Refused {
					short = i18n.T("节点被拒", "Node refused")
				}
				add(StateDegraded, &Issue{Level: "warn", Short: short, Text: text, Detail: detail})
				break speed
			}
		}
	}
	if is := a.renewIssue(snap.Providers, provider.Quota, provider.Expire); is != nil {
		add(StateDegraded, is)
	}
	if is := a.importedIssue(s, snap); is != nil {
		add(StateOK, is)
	}
	if is := a.dnsIssue(s, cs); is != nil {
		is.Short = i18n.T("DNS 未接管", "DNS bypassed")
		add(StateDegraded, is)
	}
	// The takeover works, so the light stays green; the user's list does not.
	if tk.System.Status == "on" && tk.System.Detail != "" {
		add(StateOK, &Issue{Level: "warn", Text: tk.System.Detail, Detail: i18n.T("被拒绝的内容在日志和 fishline status --json 的 takeover.written 里。", "What was refused is in the log and in takeover.written of fishline status --json.")})
	}
	// Nothing is wrong yet, so the light stays green.
	if s.Tun && a.tunStale.Load() {
		add(StateOK, &Issue{Level: "warn", Text: i18n.T("TUN 内核需要更新", "The TUN core needs updating"), Detail: i18n.T("FishLine 升级后带了新内核，TUN 还在用旧的。授权一次就能换上，网络会中断几秒。", "This version of FishLine has a newer core and TUN still runs the old one. One authorization replaces it; the network drops for a few seconds."), Action: "tun-update", Label: i18n.T("更新", "Update")})
	}
	if is := a.tunDNSIssue(s, cs, tk); is != nil {
		add(StateOK, is)
	}
	return st, all
}

func (a *App) providerView(p provider.Provider) ProviderView {
	v := ProviderView{ID: p.ID, Name: p.Name, Kind: string(p.Kind), Source: maskSource(p), Enabled: p.Enabled,
		AutoUpdate: (p.IntervalMinutes() + 59) / 60, AutoUpdateMinutes: p.IntervalMinutes(), UpdatedAt: p.UpdatedAt, Error: p.Error, Hidden: p.Hidden}
	v.Routing = a.providerRouting(p)
	if ch := p.Chain; ch != nil {
		_, kind := a.providers.Landing(p.ID)
		entry, _ := a.providers.Get(ch.EntryFrom)
		v.Chain = &ChainView{Landing: ch.Landing, LandingFrom: ch.LandingFrom, LandingKind: kind, EntryFrom: ch.EntryFrom, EntryName: entry.Name, Entry: ch.Entry}
		v.Error = a.providers.Problem(p.ID)
	}
	if u := p.Usage; u != nil {
		v.Usage = &Usage{Upload: u.Upload, Download: u.Download, Total: u.Total, Expire: u.Expire}
		v.Warn = u.Warn(time.Now())
	}
	return v
}

// renewIssue is the reminder about the first enabled provider whose plan
// warns of one of warns, with the way to its website when there is one.
func (a *App) renewIssue(provs []ProviderView, warns ...string) *Issue {
	for _, pv := range provs {
		if !pv.Enabled || pv.Usage == nil || !slices.Contains(warns, pv.Warn) {
			continue
		}
		u := provider.Usage{Upload: pv.Usage.Upload, Download: pv.Usage.Download, Total: pv.Usage.Total, Expire: pv.Usage.Expire}
		text, detail := provider.Reminder(pv.Name, pv.Warn, &u, time.Now())
		is := &Issue{Level: "warn", Short: renewShort(pv.Warn), Text: text, Detail: detail, Action: "providers", Label: i18n.T("查看", "View")}
		if a.providers == nil {
			return is
		}
		if p, ok := a.providers.Get(pv.ID); ok {
			if site := a.providers.Site(p); site != "" {
				is.Action, is.Label = "site:"+site, i18n.T("去续费", "Renew")
			}
		}
		return is
	}
	return nil
}

// renewShort is the light's word for a plan's reminder.
func renewShort(warn string) string {
	switch warn {
	case provider.Expired:
		return i18n.T("订阅已到期", "Plan ended")
	case provider.Spent:
		return i18n.T("流量已用完", "Data used up")
	case provider.Quota:
		return i18n.T("流量快用完", "Data low")
	}
	return i18n.T("订阅快到期", "Plan ending")
}

// tunShort is the light's word for a TUN that doesn't work.
func tunShort() string { return i18n.T("TUN 未生效", "TUN off") }

// maskSource hides a subscription's token: only scheme and host are shown.
func maskSource(p provider.Provider) string {
	switch p.Kind {
	case provider.Subscription:
		if u, err := url.Parse(p.Source); err == nil {
			return u.Scheme + "://" + u.Host + "/…"
		}
	case provider.File:
		return p.Source
	}
	return ""
}

func located(r locate.Result) Located {
	l := Located{Source: r.Source, IP: r.IP, ASN: r.ASN, Org: r.Org}
	if r.Place != nil {
		l.Place = &Place{Country: r.Place.Country, City: geo.Display(r.Place.City), Flag: r.Place.Flag, Lat: r.Place.Lat, Lon: r.Place.Lon}
	}
	return l
}

var _ = geo.Place{} // locate's places are geo.Places

// lanAddr is where other devices on the LAN reach the mixed port.
func lanAddr(port int) string {
	if ip := lanHost(); ip != "" {
		return fmt.Sprintf("%s:%d", ip, port)
	}
	return ""
}

// lanHost is this computer's address on the LAN, "" when it has none.
func lanHost() string {
	if onAndroid {
		return lanIPv4() // Go can't list the interfaces there
	}
	ifs, _ := net.Interfaces()
	for _, ifc := range ifs {
		addrs, _ := ifc.Addrs()
		if ip := lanIP(ifc.Flags, addrs); ip != "" {
			return ip
		}
	}
	return ""
}

// lanIP is an interface's first private IPv4 address, "" when the
// interface is down: one whose cable is out can keep its address, on
// Windows, and nothing answers there.
func lanIP(flags net.Flags, addrs []net.Addr) string {
	if flags&net.FlagUp == 0 {
		return ""
	}
	for _, ad := range addrs {
		if ip, ok := ad.(*net.IPNet); ok && ip.IP.To4() != nil && !ip.IP.IsLoopback() && ip.IP.IsPrivate() {
			return ip.IP.String()
		}
	}
	return ""
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return s
}

func copyMap[K comparable, V any](m map[K]V) map[K]V {
	out := make(map[K]V, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
