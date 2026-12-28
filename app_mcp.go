package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/FFreshFish/FishLine/internal/devnet"
	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/mcp"
	"github.com/FFreshFish/FishLine/internal/nowindow"
	"github.com/FFreshFish/FishLine/internal/routes"
	"github.com/FFreshFish/FishLine/internal/settings"
)

// mcpSocket is where the app serves MCP: in its data folder (on Windows,
// see app_socket.go), or, when that path is too long for a unix socket,
// in the temporary folder.
func mcpSocket(dataDir string) string { return mcpSocketIn(socketDir(dataDir)) }

// olderMCPSocket is where fishline 0.4.9 and before served it, "" when that
// is mcpSocket.
func olderMCPSocket(dataDir string) string {
	return olderSocket(mcpSocket(dataDir), mcpSocketIn(dataDir))
}

func mcpSocketIn(dir string) string {
	p := filepath.Join(dir, "mcp.sock")
	if len(p) < 100 {
		return p
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("fishline-%d-mcp.sock", os.Getuid()))
}

// mcpErr is why the server is not serving, "" while it is.
var mcpErr atomic.Pointer[string]

// serveMCP serves the tools until ctx is done.
func (a *App) serveMCP(ctx context.Context) {
	dropOlderSocket(olderMCPSocket(a.dataDir))
	l, err := mcp.Listen(mcpSocket(a.dataDir))
	if err != nil {
		log.Println("mcp:", err)
		e := err.Error()
		mcpErr.Store(&e)
		return
	}
	mcpErr.Store(new(string))
	a.mcpServer().Accept(ctx, l)
}

// mcpCommand is how an agent starts fishline's MCP server: this executable,
// with the argument "mcp". Screenshots replace it with the installed path.
var mcpCommand = func() string {
	exe, err := os.Executable()
	if err != nil {
		return "fish"
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return exe
}

// runMCPBridge is `fishline mcp`: it carries the agent's stdio to the running
// app, opening the app first when it is not running. An app older than
// this command, which an update has not restarted yet, is reached where
// it serves.
func runMCPBridge() error {
	data, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return err
	}
	paths := []string{mcpSocket(data)}
	if p := olderMCPSocket(data); p != "" {
		paths = append(paths, p)
	}
	return mcp.Bridge(paths, os.Stdin, os.Stdout, startOwnApp)
}

// startOwnApp opens this executable's app in the background: the .app on
// macOS, or the executable itself (which opens its window with no command)
// on Windows and Linux. Outside a bundle (go run, mygo dev) on macOS there
// is nothing to open.
func startOwnApp() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, _ = filepath.EvalSymlinks(exe)
	if runtime.GOOS == "darwin" {
		bundle := filepath.Dir(filepath.Dir(filepath.Dir(exe))) // X.app/Contents/MacOS/x
		if !strings.HasSuffix(bundle, ".app") {
			return errors.New("not inside an .app; start FishLine first")
		}
		return nowindow.Command("open", "-g", bundle).Run()
	}
	// Windows and Linux have no bundle: the app is this same executable run
	// with no command, which opens its window (main.go). Start it in the
	// background rather than wait, so it outlives this short-lived bridge.
	cmd := nowindow.Command(exe)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }() // reap it; only its launch mattered here
	return nil
}

// ---- Approval ----

// agentChange is one change an agent asked for, as the MCP page lists it.
type agentChange struct {
	At     time.Time
	Client string
	What   words
	// Outcome: "applied", "denied", "failed".
	Outcome string
	Error   string
}

var agentLog struct {
	mu   sync.Mutex
	list []agentChange // newest first
}

func (a *App) noteAgentChange(ch agentChange) {
	agentLog.mu.Lock()
	agentLog.list = append([]agentChange{ch}, agentLog.list...)
	if len(agentLog.list) > 30 {
		agentLog.list = agentLog.list[:30]
	}
	agentLog.mu.Unlock()
	if u := a.uiRef(); u != nil {
		u.settingsRedraw()
	}
}

func agentChanges() []agentChange {
	agentLog.mu.Lock()
	defer agentLog.mu.Unlock()
	return slices.Clone(agentLog.list)
}

// words are a few words in both languages, put in the interface's at the
// time they are shown.
type words struct{ zh, en string }

func (w words) String() string { return i18n.T(w.zh, w.en) }

// askAgent asks the user whether client may make the change what (detail
// says more). remember lets the rest of the connection through. Tests
// replace it.
var askAgent = func(ctx context.Context, client, what, detail string) (ok, remember bool, err error) {
	askMu.Lock() // one dialog at a time
	defer askMu.Unlock()
	if err := ctx.Err(); err != nil {
		return false, false, err
	}
	type answer struct {
		r   mygo.MessageResult
		err error
	}
	ch := make(chan answer, 1)
	go func() {
		mygo.App.Focus() // from the menu bar, the dialog must come to the front
		r, err := mygo.Dialog.Message(mygo.MessageOptions{
			Type:          mygo.MessageQuestion,
			Message:       fmt.Sprintf(i18n.T("%s 想修改 FishLine：%s", "%s wants to change fishline: %s"), client, what),
			Detail:        detail,
			Buttons:       []string{i18n.T("允许", "Allow"), i18n.T("拒绝", "Deny")},
			DefaultButton: 0, CancelButton: 1,
			CheckboxLabel: i18n.T("这次连接里不再询问", "Don't ask again for this connection"),
		})
		ch <- answer{r, err}
	}()
	select {
	case ans := <-ch:
		if ans.err != nil {
			return false, false, ans.err
		}
		return ans.r.Button == 0, ans.r.Button == 0 && ans.r.CheckboxChecked, nil
	case <-ctx.Done(): // the agent gave up, or left
		return false, false, ctx.Err()
	}
}

var askMu sync.Mutex

var errDenied = errors.New("denied")

// approve lets a change through as the policy says, asking when it is ask.
func (a *App) approve(ctx context.Context, s *mcp.Session, what words, detail string) error {
	if isLocal(s) { // the user's own command (app_cli.go): nothing to ask
		return nil
	}
	switch a.settings.Get().Policy() {
	case "allow":
		return nil
	case "deny":
		a.noteAgentChange(agentChange{At: time.Now(), Client: s.Name(), What: what, Outcome: "denied"})
		return unattendedNote(s, errors.New(i18n.T("FishLine 设置为不允许 agent 做变更（设置 > MCP）。请让用户自己修改，或请用户改这项设置。",
			"FishLine is set not to let agents make changes (Settings > MCP). Ask the user to make the change, or to change that setting.")))
	}
	if s.Get("allowed") == true {
		return nil
	}
	ok, remember, err := askAgent(ctx, s.Name(), what.String(), detail)
	if err == nil && !ok {
		err = errDenied
	}
	if err != nil {
		a.noteAgentChange(agentChange{At: time.Now(), Client: s.Name(), What: what, Outcome: "denied"})
		if errors.Is(err, errDenied) {
			return errors.New(i18n.T("用户拒绝了这次变更。", "The user denied this change."))
		}
		return unattendedNote(s, err) // the daemon's, which can't ask
	}
	if remember {
		s.Set("allowed", true)
	}
	return nil
}

// relocateAfterChange measures where the nodes the settings now use exit.
//
// The nodes a route is pinned to are measured at once: the core's groups take
// a moment to show a change, and until they do locateExits would measure the
// nodes that were in use before it. The rest of the routes follow once the
// groups are there.
func (a *App) relocateAfterChange() {
	for _, r := range a.routes() {
		if !r.Direct && r.Policy.Fixed != "" {
			a.probe(r.Policy.Fixed)
		}
	}
	time.Sleep(1500 * time.Millisecond)
	a.locateExits(false)
}

// change is an approved action: it asks, runs do, and notes the outcome.
func (a *App) change(ctx context.Context, s *mcp.Session, what words, detail string, do func() error) error {
	ran, err := a.changeOnly(ctx, s, what, detail, do)
	if ran && err == nil {
		// The change may have moved a route onto a node whose place is only
		// what its name says. Picking a node by hand measures it; a change
		// made here, or a group that moved on its own, went without, and the
		// map kept the name's guess.
		go a.relocateAfterChange()
	}
	return err
}

// changeOnly is change without looking at the nodes again, for one that
// can't move a route (a skin). ran says whether do was run.
func (a *App) changeOnly(ctx context.Context, s *mcp.Session, what words, detail string, do func() error) (ran bool, err error) {
	if err := a.approve(ctx, s, what, detail); err != nil {
		return false, err
	}
	err = do()
	if isLocal(s) { // the list is of what agents asked for
		return true, err
	}
	ch := agentChange{At: time.Now(), Client: s.Name(), What: what, Outcome: "applied"}
	if err != nil {
		ch.Outcome, ch.Error = "failed", err.Error()
	}
	a.noteAgentChange(ch)
	return true, err
}

// changeSettings is a change of the saved settings by edit: it is checked,
// shown as what it changes, approved, then saved and applied. edit runs
// again on the settings as they are then. It returns what changed.
func (a *App) changeSettings(ctx context.Context, s *mcp.Session, what words, edit func(*settings.Settings) error) ([]string, error) {
	old := a.settings.Get()
	next := old.Clone()
	if err := edit(&next); err != nil {
		return nil, err
	}
	next.Tidy() // as updateSettings will: the diff the user approves is what is saved
	if err := next.Validate(); err != nil {
		return nil, err
	}
	diff := a.settingsDiff(old, next)
	if len(diff) == 0 {
		return nil, nil
	}
	err := a.change(ctx, s, what, strings.Join(diff, "\n"), func() error {
		var editErr error
		err := a.updateSettings(func(st *settings.Settings) { editErr = edit(st) })
		return errors.Join(editErr, err)
	})
	return diff, err
}

// secretKeys are the settings an agent reads only as set or not, a dot
// before each level inside a group of them.
var secretKeys = []string{"extSecret", "authentication", "tailnet.authKey", "ageSecretKeys"}

// hiddenSecret stands for a secret that is set.
const hiddenSecret = "••••"

// settingsMap is s as its JSON keys, with the secrets hidden: secretKeys,
// and what signs in inside a link.
func settingsMap(s settings.Settings) map[string]any {
	m := settingsJSON(s)
	for _, k := range secretKeys {
		hideSecret(m, k)
	}
	return hideLinks(m).(map[string]any)
}

// settingsJSON is s as its JSON keys, with nothing hidden. Every setting is
// there: one that settings.json leaves out while it is empty is as empty as
// its kind gets.
func settingsJSON(s settings.Settings) map[string]any {
	b, _ := json.Marshal(s)
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	for _, f := range reflect.VisibleFields(reflect.TypeFor[settings.Settings]()) {
		k, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if _, ok := m[k]; ok || k == "" || k == "-" || !f.IsExported() {
			continue
		}
		m[k] = emptyJSON(f.Type)
	}
	if m["mcpPolicy"] == "" {
		m["mcpPolicy"] = "ask"
	}
	return m
}

// emptyJSON is the empty value of t as JSON reads it: a list or a map with
// nothing in it rather than null, which doesn't say what goes there.
func emptyJSON(t reflect.Type) any {
	switch t.Kind() {
	case reflect.Slice:
		return []any{}
	case reflect.Map:
		return map[string]any{}
	}
	var v any
	b, _ := json.Marshal(reflect.Zero(t).Interface())
	_ = json.Unmarshal(b, &v)
	return v
}

// linkLogin is the login a link has before its host, and linkKey the value
// of a parameter that is named as a key is. A key in the path looks like
// any other path and is not told apart.
var (
	linkLogin = regexp.MustCompile(`://[^/?#\s"]+@`)
	linkKey   = regexp.MustCompile(`(?i)([?&][^=&#\s"]*(?:token|key|secret|sig|passw|pwd|auth|credential)[^=&#\s"]*=)[^&#\s"]+`)
)

// hideInLinks is text with what signs in hidden in the links it has.
func hideInLinks(text string) string {
	return linkKey.ReplaceAllString(linkLogin.ReplaceAllString(text, "://"+hiddenSecret+"@"), "${1}"+hiddenSecret)
}

// linkSecrets are what hideInLinks hides in v, a JSON value.
func linkSecrets(v any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // & is where a parameter starts
	_ = enc.Encode(v)
	return strings.Join(append(linkLogin.FindAllString(b.String(), -1), linkKey.FindAllString(b.String(), -1)...), "\n")
}

// hideLinks is a copy of v, a JSON value, with hideInLinks done to its text.
func hideLinks(v any) any {
	switch v := v.(type) {
	case string:
		return hideInLinks(v)
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = hideLinks(e)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[k] = hideLinks(e)
		}
		return out
	}
	return v
}

// shownSites is list with what signs in hidden in its links.
func shownSites(list []routes.Target) []routes.Target {
	list = slices.Clone(list)
	for i := range list {
		list[i].URL = hideInLinks(list[i].URL)
	}
	return list
}

// hideSecret hides the secret k, one of secretKeys, in m.
func hideSecret(m map[string]any, k string) {
	if group, rest, ok := strings.Cut(k, "."); ok {
		if in, ok := m[group].(map[string]any); ok {
			hideSecret(in, rest)
		}
		return
	}
	switch v := m[k].(type) {
	case string:
		if v != "" {
			m[k] = hiddenSecret
		}
	case []any:
		for i, e := range v {
			if str, ok := e.(string); ok {
				user, _, _ := strings.Cut(str, ":")
				v[i] = user + ":" + hiddenSecret
			}
		}
	}
}

// settingsDiff is what changes from old to next, a line each, for people.
func (a *App) settingsDiff(old, next settings.Settings) []string {
	om, nm := settingsMap(old), settingsMap(next)
	or, nr := settingsJSON(old), settingsJSON(next)
	changed := i18n.T("已修改", "changed")
	keys := make([]string, 0, len(nm))
	for k := range nm {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	// Secrets are masked in what is shown, so a change is one the mask
	// hides. Compare the real values and say that it changed, never the
	// value itself: the user approving the change must see it.
	for _, k := range secretKeys {
		if secretRaw(old, k) != secretRaw(next, k) {
			out = append(out, fmt.Sprintf("%s: %s", k, changed))
		}
	}
	for _, k := range keys {
		if slices.Contains(secretKeys, k) {
			continue
		}
		if reflect.DeepEqual(or[k], nr[k]) {
			continue
		}
		if k == "rules" {
			out = append(out, a.rulesDiff(old.Rules, next.Rules)...)
			continue
		}
		// Compared as they are and shown hidden, so that a link whose login
		// alone changed is said to go and come.
		ol, ok1 := or[k].([]any)
		nl, ok2 := nr[k].([]any)
		if ok1 || ok2 {
			before := len(out)
			for _, e := range nl {
				if !slices.ContainsFunc(ol, func(o any) bool { return reflect.DeepEqual(o, e) }) {
					out = append(out, fmt.Sprintf("%s: + %v", k, hideLinks(e)))
				}
			}
			for _, e := range ol {
				if !slices.ContainsFunc(nl, func(n any) bool { return reflect.DeepEqual(n, e) }) {
					out = append(out, fmt.Sprintf("%s: − %v", k, hideLinks(e)))
				}
			}
			if len(out) == before {
				out = append(out, k+": "+i18n.T("顺序调整", "reordered"))
			}
			continue
		}
		if !reflect.DeepEqual(om[k], nm[k]) {
			out = append(out, fmt.Sprintf("%s: %v → %v", k, show(om[k]), show(nm[k])))
		}
		if linkSecrets(or[k]) != linkSecrets(nr[k]) {
			out = append(out, fmt.Sprintf("%s: %s", k, i18n.T("链接里隐藏的部分已修改", "what is hidden in its link changed")))
		}
	}
	return out
}

// secretRaw is s's secret setting k as stored, for comparing two settings
// without showing either in a diff.
func secretRaw(s settings.Settings, k string) string {
	b, _ := json.Marshal(s)
	for _, part := range strings.Split(k, ".") {
		var m map[string]json.RawMessage
		if json.Unmarshal(b, &m) != nil {
			return ""
		}
		b = m[part]
	}
	return string(b)
}

// show is a setting's value in a diff: a string as it is, "" as "".
func show(v any) string {
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func (a *App) rulesDiff(old, next []routes.UserRule) []string {
	var out []string
	for _, r := range next {
		i := slices.IndexFunc(old, r.Same)
		switch {
		case i < 0:
			out = append(out, fmt.Sprintf("rules: + %s → %s", r.Core(), routes.Title(a.route(r.Route))))
		case old[i].Route != r.Route:
			out = append(out, fmt.Sprintf("rules: %s %s → %s", r.Core(), routes.Title(a.route(old[i].Route)), routes.Title(a.route(r.Route))))
		case old[i].Core() != r.Core():
			out = append(out, fmt.Sprintf("rules: %s → %s", old[i].Core(), r.Core()))
		}
	}
	for _, r := range old {
		if !slices.ContainsFunc(next, r.Same) {
			out = append(out, fmt.Sprintf("rules: − %s → %s", r.Core(), routes.Title(a.route(r.Route))))
		}
	}
	return out
}

// ---- Lookups ----

// findRoute is the route s names: its id, its Chinese name or its title.
func (a *App) findRoute(s string) (routes.Route, error) {
	s = strings.TrimSpace(s)
	for _, r := range a.routes() {
		if strings.EqualFold(s, r.ID) || s == r.Name || strings.EqualFold(s, routes.Title(r)) {
			return r, nil
		}
	}
	ids := make([]string, len(a.routes()))
	for i, r := range a.routes() {
		ids[i] = r.ID
	}
	return routes.Route{}, fmt.Errorf("%s: %q (%s)", i18n.T("没有这条路由", "No such route"), s, strings.Join(ids, ", "))
}

// findNode is the node s names: its name in the core, or its label when
// one node has it.
func (a *App) findNode(s string) (string, error) {
	nodes := a.snapshot().Nodes
	for _, n := range nodes {
		if n.Name == s {
			return n.Name, nil
		}
	}
	var hits []string
	for _, n := range nodes {
		if strings.EqualFold(n.Display, s) || strings.EqualFold(display(n.Name), s) {
			hits = append(hits, n.Name)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return "", fmt.Errorf(i18n.T("没有这个节点: %s", "No such node: %s"), s)
	}
	return "", fmt.Errorf(i18n.T("有多个节点叫 %s，请用节点的 name", "Several nodes are called %s; use the node's name"), s)
}

// ---- Views for agents ----

// mcpConn is a connection with its route and rule as the window's list
// words them: route alone is an id, which under an imported config's
// routing is g1, g2 and so on.
type mcpConn struct {
	Conn
	RouteName string `json:"routeName,omitempty"`
	RuleName  string `json:"ruleName,omitempty"`
	WhyName   string `json:"whyName,omitempty"`
}

type mcpRoute struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	Direct  bool   `json:"direct"`
	// Reject: what this route gets is refused, not sent anywhere.
	Reject bool `json:"reject,omitempty"`
	// Ends is what the config group it is was switched to in place of a
	// node: "DIRECT", "REJECT" or "PASS", on to the config's later rules.
	Ends string `json:"ends,omitempty"`
	// Auto: the route picks its fastest node by itself.
	Auto bool `json:"auto,omitempty"`
	// Node is the node it uses now (a node's name), "" for direct.
	Node      string `json:"node,omitempty"`
	NodeLabel string `json:"nodeLabel,omitempty"`
	UserRules int    `json:"userRules"`
	// Locked is the exit lock (lock_route); Refused, that its traffic is
	// refused now, takeover being off; Unheld, that the lock does not hold
	// now, nothing bringing the group's traffic to fishline.
	Locked  bool `json:"locked,omitempty"`
	Refused bool `json:"refused,omitempty"`
	Unheld  bool `json:"unheld,omitempty"`
	// Sites are its test sites, the main one first (what an automatic
	// route chooses its node by), as the node it uses did on each.
	Sites []mcpSite `json:"sites,omitempty"`
}

type mcpNode struct {
	Name     string `json:"name"`
	Label    string `json:"label"`
	Provider string `json:"provider"`
	Type     string `json:"type"`
	// DelayMs is the last test's; 0 failed. Absent when untested.
	DelayMs *int `json:"delayMs,omitempty"`
	// RefusedBySite: that test failed because the site answered and turned
	// the node away, not because nothing answered.
	RefusedBySite bool `json:"refusedBySite,omitempty"`
	// Error is why a failed test failed, once known: "dns", the server's
	// name did not resolve; "tcp", it resolved and the node still did not
	// answer. Absent when untested, when the test passed or the site
	// refused, while the cause is being looked up, and when it can't be:
	// the settings give the nodes' names DNS servers of their own.
	Error string `json:"error,omitempty"`
	Where string `json:"where,omitempty"`
}

// mcpSite is one of a route's test sites, as the node the route uses did
// on it.
type mcpSite struct {
	Name          string `json:"name"`
	URL           string `json:"url"`
	DelayMs       *int   `json:"delayMs,omitempty"`
	RefusedBySite bool   `json:"refusedBySite,omitempty"`
}

func (a *App) mcpRoutes(snap Snapshot) []mcpRoute {
	out := make([]mcpRoute, 0, len(snap.Routes))
	for _, r := range snap.Routes {
		v := mcpRoute{ID: r.ID, Name: r.Name, Summary: r.Summary, Direct: r.Direct, Reject: r.Reject, Ends: r.Ends, Auto: r.Auto, Node: r.Node, UserRules: r.Mine, Locked: r.Locked, Refused: r.Refused, Unheld: r.Unheld}
		if r.Node != "" {
			v.NodeLabel = a.display(r.Node)
			v.Sites = mcpSites(snap, r)
		}
		out = append(out, v)
	}
	return out
}

// mcpSites lists route r's test sites, its main one first, with what the
// node it uses did on each.
func mcpSites(snap Snapshot, r RouteView) []mcpSite {
	if r.Main.URL == "" {
		return nil
	}
	site := func(name, url string, ms int, tested, refused bool) mcpSite {
		s := mcpSite{Name: name, URL: hideInLinks(url)}
		if tested {
			s.DelayMs, s.RefusedBySite = &ms, refused
		}
		return s
	}
	main := site(r.Main.Name, r.Main.URL, 0, false, false)
	for _, n := range snap.Nodes {
		if n.Name == r.Node {
			n = n.On(r.ID)
			main = site(r.Main.Name, r.Main.URL, n.Delay, n.Tested, n.Refused)
			break
		}
	}
	out := []mcpSite{main}
	for _, s := range r.Sites {
		out = append(out, site(s.Name, s.URL, s.Delay, s.Tested, s.Refused))
	}
	return out
}

// mcpNodes lists the nodes, with their delays on a route's main target.
func mcpNodes(snap Snapshot, route string) []mcpNode {
	out := make([]mcpNode, 0, len(snap.Nodes))
	for _, n := range snap.Nodes {
		n = n.On(route)
		v := mcpNode{Name: n.Name, Label: n.Display, Provider: n.Provider, Type: n.Type}
		if n.Tested {
			d := n.Delay
			v.DelayMs, v.RefusedBySite, v.Error = &d, n.Refused, n.Error
		}
		if p := n.Where.Place; p != nil {
			v.Where = strings.TrimSpace(p.Country + " " + p.City + " (" + n.Where.Source + ")")
		}
		out = append(out, v)
	}
	return out
}

type mcpRule struct {
	Kind    string `json:"kind"`
	Value   string `json:"value"`
	Route   string `json:"route"`
	Mihomo  string `json:"mihomo"`
	Matches string `json:"matches"`
}

func mcpRules(rs []routes.UserRule) []mcpRule {
	out := make([]mcpRule, 0, len(rs))
	for _, r := range rs {
		out = append(out, mcpRule{Kind: r.Kind, Value: r.Value, Route: r.Route, Mihomo: r.Core(), Matches: r.Describe()})
	}
	return out
}

// editable are the keys update_settings takes: all but what has a tool of
// its own, and the policy, which only the user sets.
func editable(s settings.Settings) []string {
	var keys []string
	for k := range settingsMap(s) {
		if !slices.Contains(notEditable, k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

var notEditable = []string{"mcpPolicy", "rules", "mode", "systemProxy", "tun", "paused", "importedRouting"}

// parseTarget reads a host, URL, domain pattern or IP into a rule of kind
// ("" guesses) for route.
func parseTarget(kind, target, route string) (routes.UserRule, error) {
	return routes.ParseRule(kind, target, route)
}

// whitelists are the lists the whitelist tools edit.
var whitelists = []string{"direct", "bypass", "lan"}

func (a *App) whitelistView(s settings.Settings) map[string]any {
	var direct []mcpRule
	for _, r := range mcpRules(s.Rules) {
		if r.Route == "direct" {
			direct = append(direct, r)
		}
	}
	if direct == nil {
		direct = []mcpRule{}
	}
	return map[string]any{
		"direct": direct,
		"bypass": s.Bypass,
		"lan":    s.LanAllowedIPs,
		"about": map[string]string{
			"direct": "Your rules sending traffic to the direct route: it goes out without a proxy, through the core.",
			"bypass": "The system proxy's exceptions: apps that follow the system proxy don't send these to FishLine at all.",
			"lan":    "Addresses on the LAN allowed to use FishLine's proxy port when allowLan is on.",
		},
	}
}

// devNetView is get_dev_network's answer.
func (a *App) devNetView(s settings.Settings) map[string]any {
	env := a.devEnv()
	dev := overlayOf(s, env)
	outbounds := slices.Clone(dev.Outbounds)
	for i, o := range outbounds {
		if o.Tsnet != nil && o.Tsnet.AuthKey != "" {
			node := *o.Tsnet
			node.AuthKey = hiddenSecret
			outbounds[i].Tsnet = &node
		}
	}
	scenarios := []map[string]any{}
	for _, sc := range devnet.Scenarios() {
		scenarios = append(scenarios, map[string]any{"id": sc.ID, "name": sc.Name(), "on": !s.DevOff && !slices.Contains(s.DevOffScenarios, sc.ID)})
	}
	return map[string]any{
		"on": !s.DevOff, "scenarios": scenarios, "extra": s.DevExtra, "found": env, "warnings": a.devReport(s, false).Warnings,
		"bypass": dev.Bypass, "noProxy": dev.NoProxy, "rules": dev.Rules, "outbounds": outbounds, "tunExclude": dev.TunExclude, "dnsPolicy": dev.Policy,
	}
}

