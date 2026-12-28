package main

// Extracted from app.go (lines 1641-2599) during FishLine architecture modularization.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/FFreshFish/FishLine/internal/core"
	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/locate"
	"github.com/FFreshFish/FishLine/internal/mihomo"
	"github.com/FFreshFish/FishLine/internal/provider"
	"github.com/FFreshFish/FishLine/internal/routes"
	"github.com/FFreshFish/FishLine/internal/settings"
	"github.com/FFreshFish/FishLine/internal/speed"
	"github.com/FFreshFish/FishLine/internal/tun"
)

// ---- Pending (loading states) ----

func (a *App) begin(key string) func() {
	a.mu.Lock()
	a.pending[key] = true
	a.mu.Unlock()
	a.emit()
	return func() {
		a.mu.Lock()
		delete(a.pending, key)
		a.mu.Unlock()
		a.noteChanges()
		a.emit()
	}
}

func (a *App) busy(key string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.pending[key]
}

// ---- Actions ----

func (a *App) setTakeover(on bool) error {
	done := a.begin("takeover")
	defer done()
	if on {
		if err := a.vpnAllowed(); err != nil {
			return err
		}
	}
	_, err := a.settings.Update(func(s *settings.Settings) {
		s.Paused = !on
		if on {
			firstWay(s)
		}
	})
	if err != nil {
		return err
	}
	return a.afterTakeover()
}

// firstWay gives s the way taking over goes by when none is picked yet:
// the system proxy, or on a phone's system, which has none, TUN, the VPN.
func firstWay(s *settings.Settings) {
	if s.SystemProxy || s.Tun {
		return
	}
	s.SystemProxy = !onMobile
	s.Tun = onMobile
}

func (a *App) setSystemProxy(on bool) error {
	if onMobile {
		// A phone's system has no system proxy: taking over is the VPN, TUN's.
		_, _ = a.settings.Update(func(s *settings.Settings) { s.SystemProxy = false })
		return a.setTun(on)
	}
	done := a.begin("entry:sys")
	defer done()
	if _, err := a.settings.Update(func(s *settings.Settings) {
		s.SystemProxy = on
		if on && s.Paused { // both switches showed off: only this one goes on
			s.Paused, s.Tun = false, false
		}
	}); err != nil {
		return err
	}
	return a.afterTakeover()
}

func (a *App) setTun(on bool) error {
	done := a.begin("entry:tun")
	defer done()
	if on {
		if err := a.vpnAllowed(); err != nil {
			return err
		}
		if err := tun.DeviceReady(); err != nil {
			return err
		}
	}
	if on && a.tunNeedsInstall() {
		if err := a.installTun(); err != nil {
			return err
		}
	} else if on {
		a.retryTunCore()
	}
	if _, err := a.settings.Update(func(s *settings.Settings) {
		s.Tun = on
		if on && s.Paused { // both switches showed off: only this one goes on
			s.Paused, s.SystemProxy = false, false
		}
	}); err != nil {
		return err
	}
	err := a.afterTakeover()
	if on && err == nil {
		a.awaitTunUp() // so that what is answered is what the core did
	}
	return err
}

// setWay picks how it takes over, "sys" or "tun", the other way going
// off; 接管 alone turns it on and off, so a pick leaves it as it is.
// Both at once is the settings window's, with setBoth.
func (a *App) setWay(way string) error {
	done := a.begin("entry:" + way)
	defer done()
	tunOn := way == "tun" || noSystemProxy // no system proxy to pick: the VPN
	if tunOn {
		if err := tun.DeviceReady(); err != nil {
			return err
		}
		if a.tunNeedsInstall() {
			if err := a.installTun(); err != nil {
				return err
			}
		} else {
			a.retryTunCore()
		}
	}
	s, err := a.settings.Update(func(s *settings.Settings) {
		s.SystemProxy, s.Tun = !tunOn, tunOn
	})
	if err != nil {
		return err
	}
	err = a.afterTakeover()
	if tunOn && !s.Paused && err == nil {
		a.awaitTunUp()
	}
	return err
}

// setBoth keeps the system proxy on beside TUN, or, off, leaves TUN alone.
// Without a system proxy (noSystemProxy) it is TUN alone either way.
func (a *App) setBoth(on bool) error {
	if !on || noSystemProxy {
		return a.setWay("tun")
	}
	if err := a.setWay("tun"); err != nil {
		return err
	}
	done := a.begin("entry:sys")
	defer done()
	if _, err := a.settings.Update(func(s *settings.Settings) { s.SystemProxy = true }); err != nil {
		return err
	}
	return a.afterTakeover()
}

// tunNeedsInstall is whether turning TUN on takes an authorization. On
// Linux an installation from before the polkit rule, or whose rule names
// another device than the settings now do, is one that does.
func (a *App) tunNeedsInstall() bool {
	a.tellTunDevice()
	return !osTun.installed(a.tunBin) || a.tunStale.Load() || osTun.needsRule(a.tunBin)
}

// tellTunDevice gives the installation the device's name as the settings
// have it now, which the rule it leaves on Linux names.
func (a *App) tellTunDevice() {
	if a.settings != nil {
		tun.SetDevice(a.settings.Get().TunDevice)
	}
}

// leaveTunCore answers a core that did not come up: when it was the copy
// TUN runs on, the bundled core takes its place, so that one failure does
// not cost the user everything else the core does, and why is kept for
// the TUN entry to show. It reports whether the core is to be started
// again, with a config built anew (TUN is out of it now).
func (a *App) leaveTunCore(err error) bool {
	var se *core.StartError
	if !errors.As(err, &se) || a.tunBin == a.coreBin || a.core.Bin != a.tunBin {
		return false
	}
	why := err.Error()
	a.tunFault.Store(&why)
	log.Println("tun: its core did not start, running the bundled one:", why)
	a.core.Stop()
	a.core.SetBin(a.coreBin)
	return true
}

// retryTunCore goes back to the copy TUN runs on after leaveTunCore left
// it, for the next config to start; and a core that is not running has
// nothing to reload, so the next config starts it whatever it was.
func (a *App) retryTunCore() {
	if a.tunFault.Swap(nil) == nil {
		return
	}
	a.core.Stop()
	a.core.SetBin(a.tunBin)
}

// tunFailed is whether TUN is wanted and is not what the user has: asking
// for it again is then a request to try again, not one already met. So it
// is for a TUN that is on without the rule that points the system's DNS
// at it (Linux): asking again is how the authorization is given where
// there is no window to click in.
func (a *App) tunFailed() bool {
	tk := a.snapshot().Takeover.Tun
	if tk.Status == "on" {
		noRule, _ := a.tunDNSState(a.core.Status())
		return noRule
	}
	return tk.Status == "error"
}

// installTun puts this version's core in the root copy and runs on it. On
// Windows nothing is installed ahead: the copy's next start, elevated,
// makes it (tun.Spawn), and that is the only prompt.
func (a *App) installTun() error {
	a.tellTunDevice()
	err := osTun.install(a.coreBin, a.tunBin)
	a.noteTunInstall(err)
	if err != nil {
		return err
	}
	a.tunInstalled()
	return nil
}

// tunInstalled moves the core to the root copy, just (re)installed.
func (a *App) tunInstalled() {
	a.tunStale.Store(false)
	a.tunFault.Store(nil)
	a.core.Stop()
	a.core.SetBin(a.tunBin)
}

// updateTun replaces a root copy older than this version, or one whose
// installation lacks what this version leaves (Linux: the polkit rule), on
// the user's word.
func (a *App) updateTun() error {
	done := a.begin("tun-update")
	defer done()
	if err := a.installTun(); err != nil {
		return err
	}
	return a.afterTakeover()
}

func (a *App) afterTakeover() error {
	err := a.applyConfigIfChanged()
	a.applySystemProxy()
	a.applySystemDNS()
	a.refresh()
	return err
}

func (a *App) setLan(on bool) error {
	done := a.begin("lan")
	defer done()
	if _, err := a.settings.Update(func(s *settings.Settings) {
		s.AllowLan = on
		if on && onAndroid {
			lanLogin(s) // a phone's shared port is never open to anyone (droidlock.go)
		}
	}); err != nil {
		return err
	}
	return a.applyConfig()
}

func (a *App) setMode(mode string) error {
	switch mode {
	case "rule", "global", "direct":
	default:
		return errors.New(i18n.T("未知模式: ", "Unknown mode: ") + mode)
	}
	done := a.begin("mode")
	defer done()
	if _, err := a.settings.Update(func(s *settings.Settings) { s.Mode = mode }); err != nil {
		return err
	}
	c, err := a.core.Client()
	if err != nil {
		return nil // applied at the next start
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// With the exit lock the core stays in rule mode: the mode is in the
	// rules (core.BuildConfig). Blocking STUN holds in rule mode alone, so
	// its lines come and go with the mode.
	if s := a.settings.Get(); s.ImportedRouting == "" && s.Routing.AnyLocked() || s.BlockSTUN {
		if err := a.applyConfig(); err != nil {
			return err
		}
		_ = c.CloseAllConnections(ctx) // old connections keep their old route otherwise
		a.refresh()
		return nil
	}
	if s := a.settings.Get(); !s.DevOff || canTailnet && s.Tailnet.On {
		// The mode is part of the rules then, so they are what changes.
		dev := overlayOf(s, a.devEnv())
		if !dev.Empty() {
			if err := a.applyConfig(); err != nil {
				return err
			}
			closeRerouted(ctx, c, dev)
			a.refresh()
			return nil
		}
	}
	if err := c.Patch(ctx, map[string]any{"mode": mode}); err != nil {
		return err
	}
	if mode == "global" {
		a.pointGlobal()
	}
	_ = c.CloseAllConnections(ctx) // old connections keep their old route otherwise
	a.refresh()
	return nil
}

// retake points the system proxy back at the core, on the user's word.
// What the system has now is another program's, so a copy already on disk
// stays: that is what the user had before fishline.
func (a *App) retake() error {
	done := a.begin("retake")
	defer done()
	err := a.pointBack()
	a.refresh()
	return err
}

func (a *App) pointBack() error {
	a.proxyMu.Lock()
	defer a.proxyMu.Unlock()
	if a.isQuitting() {
		return nil // shutdown has put the system proxy back: it stays so
	}
	s := a.settings.Get()
	return a.pointProxy(s, []int{a.effectiveMixedPort(s)}, exists(a.proxyBackup()))
}

// updateSettings changes the core's options from the 设置 page: it checks
// them, saves them and reloads the core. The system proxy follows a new
// port or bypass list. On a failure nothing is kept.
// migrateData brings the data of the app's old name, FishLine, to dir, the
// first time it runs as fishline ("FishLine Dev" to "fishline Dev" in development):
// the settings, providers, stats and the core with its root copy for TUN.
// Renames keep the copy's setuid. What dir has already stays.
func migrateData(dir string) {
	base := filepath.Base(dir)
	if !strings.HasPrefix(base, "fishline") {
		return
	}
	if _, err := os.Stat(filepath.Join(dir, "settings.json")); err == nil {
		return // moved before, or new data of its own
	}
	old := filepath.Join(filepath.Dir(dir), "FishLine"+strings.TrimPrefix(base, "fishline"))
	ents, err := os.ReadDir(old)
	if err != nil {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	for _, e := range ents {
		to := filepath.Join(dir, e.Name())
		if _, err := os.Lstat(to); err == nil {
			continue
		}
		_ = os.Rename(filepath.Join(old, e.Name()), to)
	}
	_ = os.Remove(old) // when all of it moved
}

// appOnly says whether next differs from old only in what the core does
// not see: the language, starting hidden, 轻量模式, the menu bar's speed (and the
// VPN notification's), the theme
// color, the appearance, the skin and whether it moves, the board's
// borders, the route its first card shows and how subscriptions are
// downloaded.
func appOnly(old, next settings.Settings) bool {
	next.Language, next.StartHidden, next.Accent, next.Appearance = old.Language, old.StartHidden, old.Accent, old.Appearance
	next.Lightweight = old.Lightweight
	next.Skin, next.Borders, next.CommonRegions, next.HeroRoute = old.Skin, old.Borders, old.CommonRegions, old.HeroRoute
	next.SkinStill, next.LargeText = old.SkinStill, old.LargeText
	next.TraySpeed, next.TraySpeedTwoLines, next.NoNotifySpeed = old.TraySpeed, old.TraySpeedTwoLines, old.NoNotifySpeed
	next.ToggleShortcut = old.ToggleShortcut
	next.SubscriptionViaProxy = old.SubscriptionViaProxy
	next.MCPPolicy = old.MCPPolicy                  // the MCP server's, not the core's
	next.WebDAVKeepBackups = old.WebDAVKeepBackups  // the WebDAV backup's
	next.NodeCardView = old.NodeCardView            // UI display style only
	next.AgeSecretKeys = old.AgeSecretKeys          // subscription decryption keys, applied via providers.SetAgeKeys
	next.LowMemoryMode, next.SmartAutoStop, next.AutoStopMinutes = old.LowMemoryMode, old.SmartAutoStop, old.AutoStopMinutes
	if routingCoreSame(old.Routing, next.Routing) { // a strategy is a selector's position
		next.Routing = old.Routing
	}
	if off := func(s settings.Settings) bool { return !s.ProcessingOn || len(s.Processing.Sites) == 0 }; off(old) && off(next) {
		next.ProcessingOn, next.Processing = old.ProcessingOn, old.Processing
	}
	next.Processing.Rules = old.Processing.Rules   // the engine's (settleProcessing)
	if maps.Equal(mainURLs(old), mainURLs(next)) { // only the main targets are in the config
		next.RouteTargets = old.RouteTargets
	}
	return reflect.DeepEqual(old, next)
}

// routingOnly says whether next differs from old only in the route groups,
// their targets, the user's rules and what appOnly leaves out: no node is
// another for it.
func routingOnly(old, next settings.Settings) bool {
	next.Routing, next.RouteTargets, next.Rules = old.Routing, old.RouteTargets, old.Rules
	next.ImportedTestURLs = old.ImportedTestURLs
	return appOnly(old, next)
}

func (a *App) updateSettings(fn func(*settings.Settings)) error {
	return a.updateSettingsAnd(fn, false)
}

// listenPorts are the ports the core listens on with settings s, the probe's
// aside; 0 for one that is off.
func listenPorts(s settings.Settings) []int {
	return append([]int{s.MixedPort, s.HTTPPort, s.SocksPort, s.ExtPort()}, s.ExtraPortNumbers()...)
}

// updateSettingsAnd is updateSettings; with reapply the core's config is
// built again even when the settings leave it as it was, for a change that
// comes with other providers or rule sets (importConfig).
func (a *App) updateSettingsAnd(fn func(*settings.Settings), reapply bool) error {
	a.setMu.Lock() // one change at a time: each starts from the last
	defer a.setMu.Unlock()
	done := a.begin("settings")
	defer done()
	old := a.settings.Get()
	next := old.Clone()
	fn(&next)
	next.Tidy()
	if next.Skin != old.Skin {
		a.haveSkin(next.Skin) // one that was built in once
	}
	if err := next.Validate(); err != nil {
		return err
	}
	// A port the core does not listen on yet must be free.
	had := listenPorts(old)
	for _, p := range listenPorts(next) {
		if p == 0 || slices.Contains(had, p) {
			continue // the core's already: it moves between listeners on reload
		}
		if p == a.probePort {
			return fmt.Errorf(i18n.T("端口 %d 已被 FishLine 自己占用", "Port %d is taken by FishLine itself"), p)
		}
		a.nearbyYield(p) // 附近的 FishLine listens anywhere: the core's port comes first
		l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err != nil {
			return fmt.Errorf(i18n.T("端口 %d 被其他程序占用", "Port %d is taken by another program"), p)
		}
		l.Close()
	}
	// An extra port is given a route group there is, or, while a provider's
	// own routing is in use, a group of that config. One whose group is
	// deleted later stays in the settings, closed. Only a new entry is
	// looked up: no other change reads the config for it.
	added := slices.DeleteFunc(slices.Clone(next.ExtraPorts), func(e core.ExtraPort) bool { return slices.Contains(old.ExtraPorts, e) })
	if len(added) > 0 {
		im := a.importedNow()
		for _, e := range added {
			if im != nil {
				if _, ok := im.GroupOf(e.Route); ok {
					continue
				}
			}
			if !slices.ContainsFunc(routes.Build(next.Routing, nil), func(r routes.Route) bool { return r.ID == e.Route }) {
				return fmt.Errorf(i18n.T("端口 %d 指向不存在的路由组: %s", "Port %d points at a route group that doesn't exist: %s"), e.Port, e.Route)
			}
		}
	}
	// The system must give the new keys before they are saved: another app
	// may have them.
	hotkeyChanged := next.ToggleShortcut != old.ToggleShortcut && a.hasGUI()
	if hotkeyChanged {
		if err := a.setHotkey(next.ToggleShortcut); err != nil {
			return err
		}
	}
	if _, err := a.settings.Update(func(s *settings.Settings) { *s = next }); err != nil {
		if hotkeyChanged {
			_ = a.setHotkey(old.ToggleShortcut)
		}
		return err
	}
	if next.ProcessingOn != old.ProcessingOn || !reflect.DeepEqual(next.Processing, old.Processing) {
		defer a.settleProcessing() // with what the settings are by then
	}
	if next.SubscriptionUserAgent != old.SubscriptionUserAgent {
		a.providers.SetUserAgent(next.SubscriptionUserAgent)
	}
	if !slices.Equal(next.AgeSecretKeys, old.AgeSecretKeys) {
		a.providers.SetAgeKeys(next.AgeSecretKeys)
	}
	if next.LowMemoryMode != old.LowMemoryMode {
		applyLowMemoryMode(next.LowMemoryMode)
	}
	i18n.Set(next.Language)
	if appearanceOf(next) != appearanceOf(old) && !a.headless {
		mygo.Theme.SetSource(mygo.ThemeSource(appearanceOf(next)))
	}
	if next.TraySpeed != old.TraySpeed || next.TraySpeedTwoLines != old.TraySpeedTwoLines {
		a.mon.Wake() // the rates beside the icon: now, and at their own pace
		a.trayTick()
	}
	if next.Lightweight && !old.Lightweight && a.hasGUI() && !a.winShown.Load() {
		a.armTrayTrim() // turned on from a command with the window hidden already
	}
	if !reapply && appOnly(old, next) { // the core does not care
		var err error
		if !reflect.DeepEqual(old.Routing, next.Routing) {
			err = a.followPolicies()
		}
		a.refresh()
		return err
	}
	oldEff := a.effectiveMixedPort(old)
	if next.MixedPort != old.MixedPort {
		a.activeMixedPort.Store(0)
	}
	apply := a.applyConfig
	if !reapply && routingOnly(old, next) {
		apply = a.applyRouting
	}
	if err := apply(); err != nil {
		// Back to what worked, so that the next start does not fail too.
		_, _ = a.settings.Update(func(s *settings.Settings) { *s = old })
		i18n.Set(old.Language)
		_ = a.applyConfig()
		return err
	}
	if next.TunKeepDNS != old.TunKeepDNS || (len(next.DNSHijack) == 0) != (len(old.DNSHijack) == 0) {
		a.applySystemDNS()
	}
	newEff := a.effectiveMixedPort(next)
	if next.MixedPort != old.MixedPort || newEff != oldEff {
		a.applySystemProxy(old.MixedPort, oldEff) // points the system at the new port
	} else if !slices.Equal(next.Bypass, old.Bypass) && a.proxyWanted(next) {
		if cur, err := osProxy.check(newEff); err == nil && cur.Ours {
			if err := a.enableProxy(next); err != nil {
				return err
			}
		}
	}
	if cs := a.core.Status(); next.MixedPort == old.MixedPort && (a.guarding(next) != a.guarding(old) || a.lockFallback(next, cs) != a.lockFallback(old, cs)) {
		a.applySystemProxy() // the exit lock, with takeover off or TUN lost, holds by it
	}
	a.refresh()
	return nil
}

// resetSettings puts the core's options back to FishLine's defaults.
func (a *App) resetSettings() error {
	return a.updateSettings((*settings.Settings).ResetCore)
}

// coreCall runs one controller request, with a timeout.
func (a *App) coreCall(timeout time.Duration, fn func(context.Context, *mihomo.Client) error) error {
	c, err := a.core.Client()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return fn(ctx, c)
}

// updateGeo asks the core to download the geo databases again. It answers
// at once and downloads in the background, then loads them.
func (a *App) updateGeo() error {
	done := a.begin("geo")
	defer done()
	return a.coreCall(2*time.Minute, func(ctx context.Context, c *mihomo.Client) error { return c.UpdateGeo(ctx) })
}

// flushDNS forgets the resolver's cache and its fake-ip mappings.
func (a *App) flushDNS() error {
	return a.coreCall(5*time.Second, func(ctx context.Context, c *mihomo.Client) error {
		if err := c.FlushDNS(ctx); err != nil {
			return err
		}
		return c.FlushFakeIP(ctx)
	})
}

// setOpenAtLogin makes FishLine a login item of the user, or not.
func (a *App) setOpenAtLogin(on bool) error {
	if err := mygo.App.SetOpenAtLogin(on); err != nil {
		return err
	}
	needsAdmin := loginNeedsAdmin()
	a.mu.Lock()
	a.openAtLogin = mygo.App.OpenAtLogin()
	a.loginNeedsAdmin = needsAdmin
	a.mu.Unlock()
	a.refresh()
	return nil
}

// readOpenAtLogin asks the system again: the user can change it in System
// Settings.
func (a *App) readOpenAtLogin() {
	on := mygo.App.OpenAtLogin()
	a.mu.Lock()
	changed := a.openAtLogin != on
	a.openAtLogin = on
	a.mu.Unlock()
	if changed {
		a.refresh()
	}
}

// revealConfig shows the core's runtime config where this system shows a
// file: Finder selects it, Explorer selects it, and each is asked how.
func (a *App) revealConfig() error {
	return revealFile(a.core.ConfigPath())
}

func (a *App) route(id string) routes.Route {
	for _, r := range a.routes() {
		if r.ID == id {
			return r
		}
	}
	return routes.Route{}
}

// selectNode pins a route group to node; "" sends it back to the fastest.
func (a *App) selectNode(routeID, node string) error {
	r := a.route(routeID)
	if im := a.belowNow(); im != nil && r.Below != "" { // a member of the config's group for the rest
		return a.selectMember(im.Match(), a.sourceName(node))
	}
	if r.ID == "" || !r.NodeGroups() && !r.Follows() { // a node picked stops the following
		return errors.New(i18n.T("没有这条路由", "No such route"))
	}
	if a.importedNow() != nil {
		return a.selectMember(routes.Group(r), a.sourceName(node))
	}
	// On iOS no core runs with the VPN off, and the node picked then is the
	// one the VPN starts with.
	idle := onIOS && a.core.Status().State == core.Stopped
	if _, err := a.core.Client(); err != nil && !idle {
		return err
	}
	done := a.begin("node:" + routeID)
	defer done()
	err := a.updateSettings(func(s *settings.Settings) { s.Routing.PickNode(routeID, node) })
	if err != nil {
		return err
	}
	a.keepMeasured()
	if node != "" && !idle {
		go a.probe(node)
	}
	return nil
}

// testRoute tests, now, what a route's page shows: each node the route can
// use on its main target, one request per node and a few at a time; the
// route's other sites through the node it uses; and those nodes' pings,
// which show as they come.
func (a *App) testRoute(ctx context.Context, routeID string) error {
	r := a.route(routeID)
	s := a.settings.Get()
	own := a.routeURL(s, r) != ""
	if r.ID == "" || !own && !r.NodeGroups() {
		return errors.New(i18n.T("没有这条路由", "No such route"))
	}
	if _, err := a.core.Client(); err != nil {
		return err
	}
	done := a.begin("test:" + routeID)
	defer done()
	if own {
		return a.testGroup(ctx, a.groupOfRoute(s, r))
	}
	ctx, cancel := context.WithTimeout(ctx, testWait)
	defer cancel()
	a.mu.Lock()
	px := a.proxies
	a.mu.Unlock()
	targets := s.TargetsOf(routeID)
	list := speed.OfRoute(px, r, targets[0].URL)
	var nodes []string
	for _, t := range list {
		if providerOf(t.Node) != "" {
			nodes = append(nodes, t.Node)
		}
	}
	if n := currentNode(px, r); providerOf(n) != "" {
		for _, t := range targets[1:] {
			list = append(list, speed.Target{Node: n, URL: t.URL})
		}
	}
	go a.pinger.Now(ctx, nodes) // not waited for: many servers leave a ping unanswered
	a.tests.Now(ctx, list)
	a.readTests() // the new results are in the providers' lists
	if ctx.Err() != nil {
		return errors.New(i18n.T("还没有测完，其余的结果会陆续出来", "Not all tested yet; the rest of the results will follow"))
	}
	return nil
}

// testProvider tests, now, what a provider's row shows: each of its nodes
// on the default route's main target, a few at a time, and their pings,
// which show as they come.
// The row of a config in use lists its own subscriptions' nodes too, which
// carry no marker of the source.
func (a *App) testProvider(ctx context.Context, id string) error {
	return a.testProviderOn(ctx, id, routes.Default)
}

// testProviderOn is testProvider on route's main target: what the nodes
// do for the traffic that route carries. stopProviderTest ends it early.
func (a *App) testProviderOn(ctx context.Context, id, route string) error {
	if _, err := a.core.Client(); err != nil {
		return err
	}
	s := a.settings.Get()
	own := a.routeURLs(s)[route]
	url := cmp.Or(own, mainURLs(s)[route])
	if url == "" {
		return errors.New(i18n.T("没有这条路由", "No such route"))
	}
	a.mu.Lock()
	nodes, px := slices.Clone(a.provNodes[id]), a.proxies
	a.mu.Unlock()
	if len(nodes) == 0 {
		return errors.New(i18n.T("这个来源没有可测的节点", "This source has no nodes to test"))
	}
	slices.Sort(nodes)
	done := a.begin("test-provider:" + id)
	defer done()
	ctx, cancel := context.WithTimeout(ctx, testWait)
	defer cancel()
	stopped := false
	a.mu.Lock()
	if a.testStops == nil {
		a.testStops = map[string]func(){}
	}
	a.testStops[id] = func() { stopped = true; cancel() }
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.testStops, id)
		a.mu.Unlock()
	}()
	list := make([]speed.Target, len(nodes))
	for i, n := range nodes {
		if own != "" {
			n = memberName(px, routingSource(s), n)
		}
		list[i] = speed.Target{Node: n, URL: url}
	}
	var pinged []string // a ping needs the server, which only fishline's sources say
	for _, n := range nodes {
		if providerOf(n) != "" {
			pinged = append(pinged, n)
		}
	}
	go a.pinger.Now(ctx, pinged) // not waited for: many servers leave a ping unanswered
	a.tests.Now(ctx, list)
	a.readTests()
	a.mu.Lock()
	byHand := stopped
	a.mu.Unlock()
	if ctx.Err() != nil && !byHand {
		return errors.New(i18n.T("还没有测完，其余的结果会陆续出来", "Not all tested yet; the rest of the results will follow"))
	}
	return nil
}

// stopProviderTest ends provider id's test, if one runs: what was tested
// so far stays.
func (a *App) stopProviderTest(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if stop := a.testStops[id]; stop != nil {
		stop() // under a.mu, where the test reads what it set
	}
}

func (a *App) locate(ctx context.Context, node string) error {
	_, err := a.probeErr(ctx, node)
	return err
}

// probe measures a node's exit in the background, showing "locating".
func (a *App) probe(node string) {
	if r := a.loc.Guess(node, display(node)); r.Source == "probe" {
		return
	}
	_, _ = a.probeErr(context.Background(), node)
}

func (a *App) probeErr(ctx context.Context, node string) (locate.Result, error) {
	if a.staysPrivate(node) {
		return locate.Result{Source: locate.SourceUnknown}, nil
	}
	c, err := a.core.Client()
	if err != nil {
		return locate.Result{}, err
	}
	a.mu.Lock()
	a.locating[node] = true
	a.mu.Unlock()
	a.emit()
	r, err := a.loc.Probe(ctx, c, a.probePort, node)
	a.mu.Lock()
	delete(a.locating, node)
	if node == "DIRECT" && err == nil {
		a.you = &r
	}
	a.mu.Unlock()
	a.emit()
	return r, err
}

// locateExits measures the user's own place and the nodes routes use now.
func (a *App) locateExits(force bool) {
	if force || a.you == nil {
		_, _ = a.probeErr(context.Background(), "DIRECT")
	}
	a.mu.Lock()
	px := a.proxies
	a.mu.Unlock()
	seen := map[string]bool{}
	for _, r := range a.routes() {
		if r.Direct {
			continue
		}
		if n := currentNode(px, r); n != "" && !seen[n] {
			seen[n] = true
			if force {
				_, _ = a.probeErr(context.Background(), n)
			} else {
				a.probe(n)
			}
		}
	}
}

// staysPrivate says that node has no exit to find: its config lets it reach
// a private network only, and a request for its exit IP would only fail,
// again every 10 minutes (#730).
func (a *App) staysPrivate(node string) bool {
	id := providerOf(node)
	var paths []string
	if id == "" { // a config's own groups name its nodes as it does
		s := a.settings.Get()
		im := a.sourceRouting(s)
		if im == nil {
			return false
		}
		id, paths = routingSource(s), im.NodeFiles(a.core.Dir)
	}
	var files [][]byte
	for _, path := range append(paths, a.providers.Path(id)) {
		if b, err := os.ReadFile(path); err == nil {
			files = append(files, b)
		}
	}
	return provider.PrivateNode(display(node), files...)
}

// noNode says whether name is a word of the core's own that stands where a
// group has no node: REJECT, in a range or list with nothing in it, and
// what an imported group may list or be left with.
func noNode(name string) bool {
	switch name {
	case "REJECT", "REJECT-DROP", "PASS", "PASS-RULE", "COMPATIBLE":
		return true
	}
	return false
}

// currentNode is the node a route uses now, following the groups its
// selector points through. "" if it has none (noNode).
func currentNode(px map[string]mihomo.Proxy, r routes.Route) string {
	g, ok := px[routes.Group(r)]
	if !ok {
		return ""
	}
	if g.Now == "" {
		return routes.Group(r) // a rule of an imported config may name a node
	}
	n := g.Now
	for i := 0; i < 4 && routes.Internal(r, n); i++ {
		n = px[n].Now
	}
	for i := 0; i < 16 && px[n].Now != ""; i++ { // an imported group's members may be groups
		n = px[n].Now
	}
	if routes.Internal(r, n) || noNode(n) {
		return ""
	}
	return n
}

// nodeNow is the node route r is on as the snapshot shows it: what the core
// says, or, with no core running to say (iOS with the VPN off, whose nodes
// come from the providers' files: listFileNodes), the node the group is
// fixed to, if the files still hold it. The Flutter app showed it so; a
// group that chooses its own node has none until a core chooses.
func nodeNow(px map[string]mihomo.Proxy, r routes.Route, cs core.Status) string {
	if n := currentNode(px, r); n != "" || cs.State == core.Running {
		return n
	}
	if q := r.Policy; q.Mode == routes.ModeFixed && q.Fixed != "" && !r.Follows() { // the kept strategy is not in use
		if _, ok := px[q.Fixed]; ok {
			return q.Fixed
		}
	}
	return ""
}

// noticeSwitches records a route's automatic group moving off a failed node.
// What is kept here is the core's own names: how they read is worked out when
// the note is shown (switchFor), where a.mu is not held and a name that
// changed in between shows at once.
func (a *App) noticeSwitches() {
	s := a.settings.Get()
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, r := range a.routes() {
		if r.Direct {
			continue
		}
		n := currentNode(a.proxies, r)
		prev := a.lastNode[r.ID]
		a.lastNode[r.ID] = n
		if now := a.proxies[routes.Group(r)].Now; prev == "" || prev == n || n == "" || (now != routes.Auto(r) && now != routes.Backup(r)) {
			continue
		}
		targets := s.TargetsOf(r.ID)
		if len(targets) == 0 {
			continue
		}
		failed := speed.Failed(a.proxies[prev].HistoryOf(targets[0].URL))
		a.noteSwitched(r.ID, prev, n, failed)
		if failed {
			note := &switchNote{route: r.ID, from: prev, to: n, at: time.Now()}
			a.switched = note
			a.hideSwitchAt(note)
		}
	}
}

// hideSwitchAt takes the note out when its time is up, rather than at the next
// refresh, up to two seconds later. The pointer says which note this timer is
// about: a newer switch has a timer of its own.
func (a *App) hideSwitchAt(n *switchNote) {
	time.AfterFunc(switchShow, func() {
		a.mu.Lock()
		gone := a.switched == n
		if gone {
			a.switched = nil
		}
		a.mu.Unlock()
		if gone {
			a.emit() // outside the lock: emit and snapshot take a.mu
		}
	})
}

