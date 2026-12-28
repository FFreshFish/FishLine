package main

// Extracted from app.go (lines 2600-3118) during FishLine architecture modularization.

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/FFreshFish/FishLine/internal/core"
	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/provider"
	"github.com/FFreshFish/FishLine/internal/routes"
	"github.com/FFreshFish/FishLine/internal/settings"
)

// ---- Providers ----

func (a *App) detectProvider(input string) (string, error) {
	k, err := provider.Detect(input)
	return string(k), err
}

func (a *App) addProvider(ctx context.Context, input string) (ProviderView, error) {
	return a.addProviderNamed(ctx, input, "")
}

// addProviderNamed is addProvider under name, "" for the one the provider
// has itself.
func (a *App) addProviderNamed(ctx context.Context, input, name string) (ProviderView, error) {
	done := a.begin("add")
	defer done()
	p, err := a.providers.AddNamed(ctx, a.subClient(), input, name)
	if err != nil {
		return ProviderView{}, err
	}
	return a.afterProviderAdded(p)
}

func (a *App) addProviderFile(ctx context.Context) (*ProviderView, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: mygo.CallerWindow(ctx), Title: i18n.T("添加 Provider", "Add Provider"),
		Filters: []mygo.FileFilter{{Name: i18n.T("Clash 配置或节点列表", "Clash config or node list"), Extensions: []string{"yaml", "yml", "txt", "conf"}}},
	})
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	done := a.begin("add")
	defer done()
	p, err := a.providers.AddFile(paths[0])
	if err != nil {
		return nil, err
	}
	v, err := a.afterProviderAdded(p)
	return &v, err
}

// addProviderFileAs adds a local file under name, the name a config has for
// a proxy-provider that is a local file: the config can be used from then on.
func (a *App) addProviderFileAs(ctx context.Context, name string) error {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: mygo.CallerWindow(ctx), Title: fmt.Sprintf(i18n.T("选择「%s」的文件", "Choose the file of %s"), name),
		Filters: []mygo.FileFilter{{Name: i18n.T("Clash 配置或节点列表", "Clash config or node list"), Extensions: []string{"yaml", "yml", "txt", "conf"}}},
	})
	if err != nil || len(paths) == 0 {
		return err
	}
	return a.addFileAs(paths[0], name)
}

func (a *App) addFileAs(path, name string) error {
	done := a.begin("add")
	defer done()
	p, err := a.providers.AddFile(path)
	if err != nil {
		return err
	}
	if p, err = a.providers.Rename(p.ID, name); err != nil {
		_ = a.providers.Delete(p.ID)
		return err
	}
	_, err = a.afterProviderAdded(p)
	return err
}

// reloadProvider reads a local file's Provider again from the file it came
// from. That is a file chosen on this machine; when there is none to go
// back to (pasted text, a configuration imported from elsewhere), it asks.
func (a *App) reloadProvider(ctx context.Context, id string) error {
	p, ok := a.providers.Get(id)
	if !ok {
		return fmt.Errorf(i18n.T("没有这个 Provider: %s", "No such Provider: %s"), id)
	}
	path := ""
	if p.Source == "" {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: mygo.CallerWindow(ctx), Title: fmt.Sprintf(i18n.T("选择「%s」的文件", "Choose the file of %s"), p.Name),
			Filters: []mygo.FileFilter{{Name: i18n.T("Clash 配置或节点列表", "Clash config or node list"), Extensions: []string{"yaml", "yml", "txt", "conf"}}},
		})
		if err != nil || len(paths) == 0 {
			return err
		}
		path = paths[0]
	}
	return a.reloadFile(id, path)
}

func (a *App) reloadFile(id, path string) error {
	done := a.begin("provider:" + id)
	defer done()
	if _, err := a.providers.Reload(id, path); err != nil {
		a.emit()
		return err
	}
	err := a.applyConfig()
	go a.healthCheck(id)
	return err
}

func (a *App) afterProviderAdded(p provider.Provider) (ProviderView, error) {
	if err := a.applyConfig(); err != nil {
		_ = a.providers.Delete(p.ID)
		_ = a.applyConfig()
		return ProviderView{}, fmt.Errorf(i18n.T("没有添加：加上这个 Provider 后，内核不接受新的配置。%w", "Not added: with this Provider, the core refuses the new config. %w"), err)
	}
	if p.Kind == provider.Link && a.readsNoNodes(p.ID) {
		_ = a.providers.Delete(p.ID)
		_ = a.applyConfig()
		return ProviderView{}, errors.New(i18n.T("没有添加：这个链接里读不出节点，可能没有复制完整", "Not added: no node can be read from this link; it may not have been copied whole"))
	}
	go a.healthCheck(p.ID)
	return a.providerView(p), nil
}

// readsNoNodes says whether the running core found no node in provider id.
// The core is asked, not a reading of our own, since it takes kinds of links
// that nothing here parses. False when it can't be asked: iOS with the VPN
// off has none running.
func (a *App) readsNoNodes(id string) bool {
	c, err := a.core.Client()
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p, err := c.ProxyProvider(ctx, "p-"+id)
	return err == nil && len(p.Proxies) == 0
}

// healthCheck tests a provider's nodes and locates the ones in use. A
// provider being tested already is waited for, not tested again.
func (a *App) healthCheck(id string) {
	a.sweeps.Now(context.Background(), []string{id})
	a.readTests()
	a.locateExits(false)
}

func (a *App) updateProvider(ctx context.Context, id string) error {
	done := a.begin("provider:" + id)
	defer done()
	if _, err := a.providers.Update(ctx, a.subClient(), id); err != nil {
		a.emit()
		return err
	}
	err := a.applyConfig()
	go a.healthCheck(id)
	return err
}

// setProviderSource points subscription id at another link, keeping it
// the same provider to everything that refers to it. The new link is
// downloaded and checked first; if it won't do, nothing changes.
func (a *App) setProviderSource(ctx context.Context, id, src string) error {
	done := a.begin("provider:" + id)
	defer done()
	if _, err := a.providers.SetSource(ctx, a.subClient(), id, src); err != nil {
		return errors.New(redact(err, src))
	}
	err := a.applyConfig()
	go a.healthCheck(id)
	return err
}

func (a *App) updateAll(ctx context.Context) error {
	done := a.begin("providers")
	defer done()
	var errs []error
	for _, p := range a.providers.List() {
		if p.Kind == provider.Subscription && p.Enabled {
			if _, err := a.providers.Update(ctx, a.subClient(), p.ID); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", p.Name, err))
			}
		}
	}
	if err := a.applyConfig(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// autoUpdate downloads the subscriptions and the rule sets that are due.
func (a *App) autoUpdate() {
	a.autoUpdateProviders(time.Now())
	a.autoUpdateRuleSets()
	a.autoUpdatePacks()
}

// autoUpdateProviders downloads the subscriptions that are due, and has the
// core load them only if one of them came back different. Loading is a
// reload of the core's config: every node is tested again and every
// connection through a subscription's node is closed, which a subscription
// checked each half hour must not cost when it says what it said (#460).
// It reports whether the core was given a new config.
func (a *App) autoUpdateProviders(now time.Time) bool {
	ids := a.providers.Due(now)
	changed := false
	for _, id := range ids {
		_, diff, err := a.providers.UpdateChanged(context.Background(), a.subClient(), id)
		if err != nil {
			log.Println("auto update:", err)
		}
		changed = changed || diff
	}
	if changed {
		_ = a.applyConfig()
	} else if len(ids) > 0 {
		a.emit() // when it was updated, its usage, or why it failed
	}
	return changed
}

func (a *App) setProviderEnabled(id string, on bool) error {
	done := a.begin("provider:" + id)
	defer done()
	if _, err := a.providers.SetEnabled(id, on); err != nil {
		return err
	}
	return a.applyConfig() // a disabled source's routing stops, and comes back with it
}

func (a *App) renameProvider(id, name string) error {
	p, err := a.providers.Rename(id, name)
	// A config's local file is found by its name: one in use may have just
	// gained or lost its file.
	if err == nil && p.Kind == provider.File && routingSource(a.settings.Get()) != "" {
		return a.applyConfig()
	}
	a.emit()
	return err
}

// moveProvider gives provider id the place of provider to. Their order is
// that of the nodes everywhere, the core's groups too.
func (a *App) moveProvider(id, to string) error {
	moved, err := a.providers.Move(id, to)
	if err != nil || !moved {
		return err
	}
	return a.applyConfig()
}

// setAutoUpdate sets how often a subscription updates by itself, in
// minutes; 0 never.
func (a *App) setAutoUpdate(id string, minutes int) error {
	_, err := a.providers.SetAutoUpdateMinutes(id, minutes)
	a.emit()
	return err
}

func (a *App) deleteProvider(id string) error {
	done := a.begin("provider:" + id)
	defer done()
	if err := a.providers.Delete(id); err != nil {
		return err
	}
	if s := a.settings.Get(); routingSource(s) == id || s.ImportedTestURLs[id] != nil {
		if _, err := a.settings.Update(func(s *settings.Settings) {
			delete(s.ImportedTestURLs, id)
			if routingSource(*s) == id {
				s.ImportedRouting, s.Routing.Below = "", ""
			}
		}); err != nil {
			return err
		}
	}
	return a.applyConfig()
}

// hideNode removes node (its full name) from its provider, or with hide
// false brings it back. It stays removed through the provider's updates.
// The route groups that picked it by hand are left as they are: one whose
// range or list it was all of shows as broken, as when a subscription drops
// a node, and is whole again once the node is restored. pickedBy names them.
// When the provider's own routing is in use, the node leaves that too
// (core.Imported.Without).
func (a *App) hideNode(node string, hide bool) (pickedBy []string, err error) {
	i := strings.LastIndex(node, core.NodeSep)
	if i < 0 {
		return nil, fmt.Errorf(i18n.T("「%s」不是来自 Provider 的节点", "%s is no Provider's node"), node)
	}
	id, name := node[i+len(core.NodeSep):], node[:i]
	done := a.begin("provider:" + id)
	defer done()
	if _, err := a.providers.Hide(id, name, hide); err != nil {
		return nil, err
	}
	a.dropImported() // the routing in use may be this provider's: read it again without the node
	if hide {
		pickedBy = a.pickedBy(node)
	}
	return pickedBy, a.applyConfig()
}

// hideNodes is hideNode for several nodes at once, of any providers, with
// one apply: a group of nodes taken out or brought back together.
func (a *App) hideNodes(nodes []string, hide bool) (pickedBy []string, err error) {
	byProv := map[string][]string{}
	var ids []string
	for _, node := range nodes {
		i := strings.LastIndex(node, core.NodeSep)
		if i < 0 {
			return nil, fmt.Errorf(i18n.T("「%s」不是来自 Provider 的节点", "%s is no Provider's node"), node)
		}
		id := node[i+len(core.NodeSep):]
		if _, ok := byProv[id]; !ok {
			ids = append(ids, id)
		}
		byProv[id] = append(byProv[id], node[:i])
	}
	if len(ids) == 0 {
		return nil, nil
	}
	for _, id := range ids {
		done := a.begin("provider:" + id)
		defer done()
	}
	for _, id := range ids {
		for _, name := range byProv[id] {
			if _, err := a.providers.Hide(id, name, hide); err != nil {
				return nil, err
			}
		}
	}
	a.dropImported()
	if hide {
		for _, node := range nodes {
			for _, t := range a.pickedBy(node) {
				if !slices.Contains(pickedBy, t) {
					pickedBy = append(pickedBy, t)
				}
			}
		}
	}
	return pickedBy, a.applyConfig()
}

// pickedBy are the titles of the route groups that name node in their
// strategy: as their fixed node, on their list, or in their inclusion range.
func (a *App) pickedBy(node string) []string {
	var out []string
	for _, r := range a.routes() {
		q := r.Policy
		if q.Fixed == node || slices.Contains(q.Order, node) || (!q.ExceptNodes && slices.Contains(q.Nodes, node)) {
			out = append(out, routes.Title(r))
		}
	}
	return out
}

// ---- The user's rules ----

// addRule sends r's traffic to its route, in place of an older rule for
// the same traffic. Connections it matches that went elsewhere are closed,
// so that the change shows at once: their apps connect again, by the new
// way. It returns how many were closed.
func (a *App) addRule(r routes.UserRule) (int, error) {
	if err := a.rulesEditable(); err != nil {
		return 0, err
	}
	if a.route(r.Route).ID == "" {
		return 0, errors.New(i18n.T("没有这条路由", "No such route"))
	}
	if err := appRuleWorks(r); err != nil {
		return 0, err
	}
	if appSkipsFishLine(r, excludedApps(a.settings.Get())) { // vpn_rules.go
		return 0, skipsFishLineErr(r.Value)
	}
	if err := a.updateSettings(func(s *settings.Settings) {
		s.Routing.Claim(s.Rules, r)
		s.Rules = routes.Upsert(s.Rules, r)
	}); err != nil {
		return 0, err
	}
	return a.reroute(r, r.Route), nil
}

// appRuleWorks refuses a new rule for an application where the core cannot
// tell applications apart (routes.AppRules): it would be kept and never
// match. One that came with imported settings stays, and can be removed.
func appRuleWorks(r routes.UserRule) error {
	if r.Kind == routes.KindApp && !routes.AppRules {
		return errors.New(i18n.T("这个系统上内核认不出连接来自哪个应用，按应用的规则不会生效", "On this system the core can't tell which app opened a connection, so a rule for an app would never match"))
	}
	return nil
}

// removeRule takes out the rule for r's traffic, and closes the
// connections it matched.
func (a *App) removeRule(r routes.UserRule) (int, error) {
	if err := a.updateSettings(func(s *settings.Settings) { s.Rules = routes.Remove(s.Rules, r) }); err != nil {
		return 0, err
	}
	return a.reroute(r, ""), nil
}

// reroute closes the open connections r matches that are not on route
// keep. A failure only leaves them open: the rule holds for new ones.
func (a *App) reroute(r routes.UserRule, keep string) int {
	if r.Kind == routes.KindApp {
		return a.rerouteWhere(func(_, _, process, path string) bool { return r.MatchesApp(process, path) }, keep)
	}
	return a.rerouteBy(r.Matches, keep)
}

// closeUnmatched closes the connections no rule matched, so that a change
// of where they go shows. It reports how many it closed.
func (a *App) closeUnmatched() int {
	c, err := a.core.Client()
	if err != nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	snap, err := c.Connections(ctx)
	if err != nil {
		return 0
	}
	var ids []string
	for _, cn := range snap.Connections {
		if cn.Rule == "Match" {
			ids = append(ids, cn.ID)
		}
	}
	if len(ids) > 0 && a.closeConns(ids) == nil {
		a.mon.Wake()
		return len(ids)
	}
	return 0
}

// setLocked turns route group id's exit lock on or off, and closes its
// connections, so that they open again the way the lock says.
func (a *App) setLocked(id string, on bool) error {
	if !routes.Lockable(id) {
		return fmt.Errorf(i18n.T("路由组 %s 不能锁定出口", "Route group %s can't have its exit locked"), id)
	}
	if err := a.updateSettings(func(s *settings.Settings) { s.Routing.SetLocked(id, on) }); err != nil {
		return err
	}
	a.closeRoute(id)
	return nil
}

// closeRoute closes the connections on route group id, so that a change of
// where it leaves shows. It reports how many it closed.
func (a *App) closeRoute(id string) int {
	if id == routes.Default {
		return a.closeUnmatched()
	}
	c, err := a.core.Client()
	if err != nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	snap, err := c.Connections(ctx)
	if err != nil {
		return 0
	}
	var ids []string
	for _, cn := range snap.Connections {
		if len(cn.Chains) > 0 && a.routeOfGroup(cn.Chains[len(cn.Chains)-1], cn.Rule) == id {
			ids = append(ids, cn.ID)
		}
	}
	if len(ids) > 0 && a.closeConns(ids) == nil {
		a.mon.Wake()
		return len(ids)
	}
	return 0
}

// rerouteBy is reroute for whatever match catches.
func (a *App) rerouteBy(match func(host, ip string) bool, keep string) int {
	return a.rerouteWhere(func(host, ip, _, _ string) bool { return match(host, ip) }, keep)
}

// rerouteWhere is rerouteBy with the program that connected, as the core
// names it, and its path.
func (a *App) rerouteWhere(match func(host, ip, process, path string) bool, keep string) int {
	c, err := a.core.Client()
	if err != nil {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	snap, err := c.Connections(ctx)
	if err != nil {
		return 0
	}
	var ids []string
	for _, cn := range snap.Connections {
		host := cn.Metadata.Host
		if host == "" {
			host = cn.Metadata.SniffHost
		}
		if !match(host, cn.Metadata.DestinationIP, cn.Metadata.Process, cn.Metadata.ProcessPath) {
			continue
		}
		group := ""
		if len(cn.Chains) > 0 {
			group = cn.Chains[len(cn.Chains)-1]
		}
		if keep == "" || a.routeOfGroup(group, cn.Rule) != keep {
			ids = append(ids, cn.ID)
		}
	}
	if len(ids) > 0 && a.closeConns(ids) == nil {
		a.mon.Wake()
		return len(ids)
	}
	return 0
}

