package main

// Extracted from app.go (lines 1156-1640) during FishLine architecture modularization.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FFreshFish/FishLine/internal/core"
	"github.com/FFreshFish/FishLine/internal/devnet"
	"github.com/FFreshFish/FishLine/internal/routes"
	"github.com/FFreshFish/FishLine/internal/settings"
	"github.com/FFreshFish/FishLine/internal/sysproxy"
)

// ---- Config ----

func (a *App) takeoverOn(s settings.Settings) bool { return !s.Paused && (s.SystemProxy || s.Tun) }

// guarding says whether the exit lock holds while takeover is off: a route
// group of fishline's own has it, so the system proxy stays on the core, which
// lets everything out directly but that group's traffic, which it refuses
// (core.Input.Guard). Not in a container, which has no system proxy: there
// the ports keep the lock (app_container_egress.go).
func (a *App) guarding(s settings.Settings) bool {
	return !a.takeoverOn(s) && locks(s) && !inContainer()
}

// locks says whether a route group of fishline's own has the exit lock.
func locks(s settings.Settings) bool { return s.ImportedRouting == "" && s.Routing.AnyLocked() }

// tunLost says whether TUN, which takeover is to go by, is known not to
// carry traffic: it has no installation, its core did not start or is not
// running, or the core could not bring the device up. A core that is
// starting has lost nothing yet.
func (a *App) tunLost(s settings.Settings, cs core.Status) bool {
	if !s.Tun || !a.takeoverOn(s) {
		return false
	}
	return !a.tunWanted(s) || cs.State == core.Failed || a.tunDown(cs) != ""
}

// lockFallback says whether the exit lock is left to the system proxy
// though the user's takeover is by TUN alone: TUN is lost, so nothing
// would bring the locked groups' traffic to the core, and it would leave
// directly. The system proxy points at the core until TUN is back, as it
// does for the lock while takeover is off; the core's rules stay
// takeover's, so those groups go by their nodes.
func (a *App) lockFallback(s settings.Settings, cs core.Status) bool {
	return a.takeoverOn(s) && !s.SystemProxy && locks(s) && a.tunLost(s, cs)
}

// noSystemProxy is onMobile: a phone's system has no system proxy, and its
// takeover is the VPN, TUN's (app_android.go, app_ios.go), so nothing here
// turns one on, whatever a settings file says. A test sets it.
var noSystemProxy = onMobile

// proxyWanted says whether the system proxy is to point at the core: for
// takeover, for the exit lock while takeover is off, or for the exit lock
// while the TUN that takeover goes by is lost.
func (a *App) proxyWanted(s settings.Settings) bool {
	if noSystemProxy {
		return false
	}
	if a.takeoverOn(s) && s.SystemProxy || a.guarding(s) {
		return true
	}
	return a.takeoverOn(s) && s.Tun && locks(s) && a.lockFallback(s, a.core.Status())
}

// applyConfig rebuilds the runtime config and makes the core use it.
func (a *App) applyConfig() error { return a.applyConfigKeep(false, false) }

// applyConfigIfChanged is applyConfig for a change that may leave the
// core's config as it was, as the system proxy's switch does: then the core
// keeps what it has. A reload would build every provider and group anew,
// and the core then tests every node on each route's target again, which
// with a big subscription is seconds of a busy core for nothing (#200).
func (a *App) applyConfigIfChanged() error { return a.applyConfigKeep(true, false) }

// applyRouting is applyConfig for a change of the route groups alone, as
// ticking a node in 挑选: every node stays as it was, and so do the tests
// of it the view shows, which the core drops with its old providers. Were
// they dropped, every node would read as not tested and the list would
// move while the user picks (#282).
func (a *App) applyRouting() error { return a.applyConfigKeep(false, true) }

func (a *App) applyConfigKeep(keep, sameNodes bool) error {
	began := time.Now()
	if sameNodes {
		a.mu.Lock()
		shown := a.nodeProxies
		a.mu.Unlock()
		a.carry.Keep(shown)
	}
	a.dropImported() // a provider's file, or whether it is in use, may have changed
	s := a.settings.Get()
	a.mon.SetLogLevel(s.LogLevel)
	a.core.SetLogLevel(s.LogLevel)
	a.core.SetExternalController(s.ExtController, s.ExtSecret)
	a.useTunCore(s)
	a.ensureIPv6(s)
	im := a.sourceRouting(s)
	prevMixed := a.effectiveMixedPort(s)
	var build time.Duration
	kept, err := a.applyDev(s, func(dev devnet.Overlay) ([]byte, error) {
		defer func(t time.Time) { build += time.Since(t) }(time.Now())
		return a.buildConfig(s, dev, im)
	}, keep)
	if err == nil {
		newMixed := a.effectiveMixedPort(s)
		a.coreBoundMixed.Store(int32(newMixed))
		if a.tunOn(s) {
			a.coreBoundDNS.Store(a.activeDNSPort.Load())
		} else {
			a.coreBoundDNS.Store(0)
		}
		if prevMixed > 0 && newMixed != prevMixed && a.proxyWanted(s) {
			a.applySystemProxy(prevMixed)
		}
	} else if !a.coreIsRunning() {
		a.coreBoundMixed.Store(0)
		a.coreBoundDNS.Store(0)
	}
	if kept {
		a.mon.Note("fishline: config unchanged, the core keeps it (build " + strconv.FormatInt(build.Milliseconds(), 10) + "ms)")
		a.syncGateway()
		a.refresh()
		return nil
	}
	applied := time.Now()
	defer func() { a.mon.Note(applyNote(err, began, applied, time.Now(), build, a.core.Timing())) }()
	if err != nil || !sameNodes {
		a.carry.Drop() // the nodes may be other ones now
	}
	if err != nil {
		a.emit()
		return err
	}
	if s.Mode == "global" {
		a.pointGlobal()
	}
	a.adoptSelections()
	logPolicyErr(a.followPolicies())
	a.mu.Lock()
	a.nodesAt, a.listed = time.Time{}, nodeLists{} // providers may hold other nodes now
	a.mu.Unlock()
	a.tests.Forget() // and the core has none of its results any more, but what carry holds
	a.names.forget()
	a.syncGateway()
	a.tailnetApplied() // Android's built-in Tailscale (app_tailnet.go)
	a.refresh()
	return nil
}

// applyNote is the line applyConfig leaves in the log: how long a change
// of the config took and where the time went, for a report of a slow
// switch to say which part was slow (#60). check is `mihomo -t`, which a
// running core that accepts the config spares.
func applyNote(err error, began, applied, done time.Time, build time.Duration, t core.ApplyTiming) string {
	ms := func(d time.Duration) string { return strconv.FormatInt(d.Milliseconds(), 10) + "ms" }
	what := "config applied"
	if err != nil {
		what = "config not applied"
	}
	check := "by the running core"
	if t.Check > 0 {
		check = ms(t.Check)
	}
	parts := []string{"build " + ms(build), "check " + check}
	if t.Start > 0 {
		parts = append(parts, "core start "+ms(t.Start))
	} else {
		parts = append(parts, "reload "+ms(t.Reload))
	}
	if err == nil {
		parts = append(parts, "after "+ms(done.Sub(applied)))
	}
	return "fishline: " + what + " in " + ms(done.Sub(began)) + " (" + strings.Join(parts, ", ") + ")"
}

// buildConfig is the core's config for s; im, if not nil, is the provider's
// routing s uses, in place of the route groups or under them (Plan.Below).
func (a *App) buildConfig(s settings.Settings, dev devnet.Overlay, im *core.Imported) ([]byte, error) {
	var refs []core.ProviderRef
	var entries []core.Entry
	for _, p := range a.providers.List() {
		if p.Chain != nil {
			if !p.Enabled {
				continue
			}
			if _, err := a.providers.SyncLanding(p.ID); err != nil {
				log.Println("composite node", p.ID+":", err)
			}
			// One that can't carry anything is left out, as a provider
			// turned off is: its row says why.
			if a.providers.Problem(p.ID) != "" {
				continue
			}
			refs = append(refs, core.ProviderRef{ID: p.ID, Path: a.providers.Path(p.ID), Only: []string{p.Chain.Landing}, Via: core.EntryGroup(p.ID), Payload: a.providers.Payload(p.ID)})
			entries = append(entries, core.Entry{ID: p.ID, Provider: p.Chain.EntryFrom, Nodes: a.providers.EntryNodes(p.ID), Fastest: p.Chain.Entry == ""})
			continue
		}
		if !p.Enabled {
			continue
		}
		// A config's own proxy-providers come with its routing when that is
		// in use; otherwise its inline ones are its nodes. One whose nodes
		// are all downloaded ones is no node file: the core refuses a file
		// without `proxies`.
		ref := core.ProviderRef{ID: p.ID, Path: a.providers.Path(p.ID), Hidden: p.Hidden}
		if im == nil || s.ImportedRouting != p.ID {
			ref.Payload = a.providers.Payload(p.ID)
		}
		if ref.Payload != nil || a.providers.OwnNodes(p.ID) {
			refs = append(refs, ref)
		}
	}
	all := a.routes()
	var below *core.Imported
	if im != nil && s.ImportedRouting == "" {
		// Built for im's names: it may be an update not in use yet (vetUpdate).
		below, im = im, nil
		all = routes.Build(s.Routing, s.Rules)
		routes.ApartFrom(all, below.Names)
	}
	scopes, orders := a.nodeLists(all)
	tun := a.tunOn(s)
	mixedPort := a.resolveMixedPort(s)
	dnsPort := 0
	tunInet4 := ""
	if tun {
		dnsPort = a.resolveLocalDNSPort()
		if runtime.GOOS == "windows" && !onMobile {
			tunInet4 = defaultWindowsTunInet4
		}
	}
	refused := core.Refusals{}
	b, err := core.BuildConfig(core.Input{
		Refused: refused, Providers: refs, Entries: entries, RuleSets: a.ruleSetRefs(s), Routes: all, UserRules: routes.Active(all, s.Rules), Scopes: scopes, Orders: orders, Mode: s.Mode, MixedPort: mixedPort, LocalDNSPort: dnsPort, TunInet4Address: tunInet4, AllowLan: s.AllowLan,
		Tun:     tun,
		Guard:   a.guarding(s),
		Gateway: a.gatewayOn(s), GatewayLAN: a.stunLAN(s), GatewayAddr: a.gatewayAddr(s),
		LogLevel: s.LogLevel, TestURL: s.TestURL, MainURLs: mainURLs(s), GroupURLs: s.ImportedTestURLs[routingSource(s)], ProbePort: a.probePort, Controller: a.core.ControllerFields(), Finish: coreFinish,
		Options: tunOptions(s, tun), Dev: dev, IPv6Usable: a.devEnv().IPv6.Usable, Imported: im, Below: below, Devices: a.deviceRoutes(s),
		Process: a.coreProcessing(s),
	})
	switch {
	case err != nil: // the core keeps the one it has
	case im != nil:
		a.refusals.Store(nil)
	default:
		a.refusals.Store(&refused)
	}
	return b, err
}

// coreLoaded does what an apply left for a core that was still loading its
// config, which reading the groups would have spoilt (core.Manager.Groups).
func (a *App) coreLoaded() {
	a.adoptSelections()
	logPolicyErr(a.followPolicies())
	a.refresh()
}

// pointGlobal makes global mode use the default route.
func (a *App) pointGlobal() {
	if c, err := a.core.Client(); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = c.Select(ctx, "GLOBAL", routes.Group(a.route(routes.Default)))
	}
}

// osProxy is what changes the system proxy. Tests replace it, so that they
// can never change the machine's settings.
var osProxy = struct {
	enable    func(host string, port int, bypass []string) error
	disable   func() error
	snapshot  func() (sysproxy.Saved, error)
	restore   func(context.Context, sysproxy.Saved) error
	listening func(ctx context.Context, host string, port int) bool
	// written is what the last enable gave the OS, and what the OS refused.
	written func() sysproxy.Written
	// check reads the system proxy and tells whether it points at port.
	// It is here so that a test does not read the proxy of the machine it
	// runs on, which a running fishline may have pointed at the same port.
	check func(port int) (sysproxy.Status, error)
}{sysproxy.Enable, sysproxy.Disable, sysproxy.Snapshot, sysproxy.Restore, sysproxy.Listening, sysproxy.LastWrite, sysproxy.Check}

// applySystemProxy makes the OS match the settings. prev are mixed ports
// the system may still point at, as after the port changed.
func (a *App) applySystemProxy(prev ...int) {
	a.proxyMu.Lock()
	defer a.proxyMu.Unlock()
	if a.isQuitting() {
		return // shutdown has put the system proxy back: it stays so
	}
	s := a.settings.Get()
	port := a.effectiveMixedPort(s)
	want := a.proxyWanted(s)
	cur, err := osProxy.check(port)
	if err != nil {
		return
	}
	switch {
	case want && !cur.Ours:
		if err := a.enableProxy(s, prev...); err != nil {
			log.Println("system proxy:", err)
		}
	case !want && cur.Ours:
		if err := a.disableProxy(context.Background(), port); err != nil {
			log.Println("system proxy:", err)
		}
	case !want:
		a.dropProxyBackup() // left by a crash, and the proxy has moved on since
		if a.takeoverOn(s) && s.Tun {
			a.clearDeadLoopbackProxy(cur)
		}
	}
}

// proxyBackup is the system proxy as it was before FishLine took it over. It is
// kept on disk, so that a crash does not lose it.
func (a *App) proxyBackup() string { return filepath.Join(a.dataDir, "sysproxy-before.json") }

// enableProxy points the system proxy at the core. The first time, it
// keeps what the system had, for disableProxy to put back; while the
// system still points at FishLine (s's port, or one of prev), it keeps the
// first copy.
func (a *App) enableProxy(s settings.Settings, prev ...int) error {
	port := a.effectiveMixedPort(s)
	ports := append([]int{port}, prev...)
	if s.MixedPort != port && s.MixedPort > 0 {
		ports = append(ports, s.MixedPort)
	}
	keep := false
	if exists(a.proxyBackup()) {
		for _, p := range ports {
			if cur, err := osProxy.check(p); err == nil && cur.Ours {
				keep = true
			}
		}
	}
	return a.pointProxy(s, ports, keep)
}

// pointProxy does enableProxy's work: unless keep says the copy on disk
// stays, it first replaces that with what the system has, without ports.
// A failure is kept for the status to tell: it is not another program's doing.
func (a *App) pointProxy(s settings.Settings, ports []int, keep bool) error {
	failed, err := a.writeProxy(s, ports, keep)
	a.mu.Lock()
	a.proxyErr, a.failed = "", failed
	if err != nil {
		a.proxyErr = failure(err)
	}
	a.proxyAdmin.Store(needsAdmin(err))
	a.mu.Unlock()
	return err
}

// writeProxy says, when the OS refused the write, what retryWrite needs to
// try it again. The copy on disk is done by then, whatever the write left.
func (a *App) writeProxy(s settings.Settings, ports []int, keep bool) (*failedWrite, error) {
	if !keep {
		saved, err := osProxy.snapshot()
		if err != nil {
			return nil, fmt.Errorf("reading the system proxy: %w", err)
		}
		saved.Forget(ports...)
		b, err := json.MarshalIndent(saved, "", "  ")
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(a.proxyBackup(), b, 0o600); err != nil {
			return nil, err
		}
	}
	bypass := a.bypassOf(s)
	err := osProxy.enable("127.0.0.1", a.effectiveMixedPort(s), bypass)
	a.noteWritten()
	if err != nil {
		left, serr := osProxy.snapshot()
		if serr != nil {
			return nil, err // no telling later whether another program came
		}
		return &failedWrite{left: left, inputs: a.writeInputs(s)}, err
	}
	a.dev.mu.Lock()
	a.dev.bypass = bypass
	a.dev.mu.Unlock()
	return nil, nil
}

// noteWritten puts in the log what the OS refused of the write just made,
// or what did not fit in it, once for each such outcome: the 2 s and 30 s
// rounds write the same again.
func (a *App) noteWritten() {
	w := osProxy.written()
	line := ""
	if w.Refused != nil || slices.ContainsFunc(w.Dropped, func(d sysproxy.Dropped) bool { return d.Why != "ipv6" }) {
		line = w.Line()
	}
	a.mu.Lock()
	same := line == a.writtenLine
	a.writtenLine = line
	a.mu.Unlock()
	if line != "" && !same {
		log.Println("system proxy:", line)
	}
}

// proxyRetries is how many times a write the OS refused is tried again. With
// the waits of retryWrite that is over some ten minutes, enough for what
// passes; a write that can never work costs a handful of tries, on every OS,
// without telling the errors apart.
const proxyRetries = 5

// failedWrite is a write of the system proxy that the OS refused. Fields
// change under proxyMu only.
type failedWrite struct {
	left   sysproxy.Saved // the system proxy just after it
	inputs string         // what the write was made from: see writeInputs
	tries  int            // tried again so many times
	wait   int            // devLoop ticks before the next try
}

// writeInputs is what a write depends on besides the OS: when it changes, a
// write that failed may work, and the tries start over.
func (a *App) writeInputs(s settings.Settings) string {
	env := a.devEnv()
	return strings.Join(append([]string{env.PrimaryIface, overlayOf(s, env).Fingerprint()}, s.Bypass...), "\n")
}

// coreUp says whether there is a core for the system proxy to point at.
var coreUp = func(a *App) bool { return a.core.Status().State == core.Running }

// retryWrite tries again a write of the system proxy that the OS refused.
// That is fishline finishing what it was asked to do, unlike taking the proxy
// back from another program, which only the user decides: so nothing happens
// without a failure of fishline's own on record, and once the system proxy is
// no longer as the failure left it, fishline lets it be. The caller holds proxyMu.
func (a *App) retryWrite(s settings.Settings) {
	a.mu.Lock()
	f, why := a.failed, a.proxyErr
	if why == "" {
		a.failed = nil
	}
	a.mu.Unlock()
	if f == nil || why == "" || !coreUp(a) {
		return
	}
	if in := a.writeInputs(s); in != f.inputs {
		f.inputs, f.tries, f.wait = in, 0, 0
	}
	if f.tries >= proxyRetries {
		return
	}
	if f.wait > 0 {
		f.wait--
		return
	}
	port := a.effectiveMixedPort(s)
	cur, err := osProxy.check(port)
	if err != nil || cur.Ours {
		return // the next refresh clears the failure of a proxy that is ours
	}
	now, err := osProxy.snapshot()
	if err != nil {
		return
	}
	if !reflect.DeepEqual(now, f.left) {
		a.mu.Lock()
		a.failed = nil
		a.mu.Unlock()
		log.Println("system proxy: changed since the failed write, not trying again")
		return
	}
	// The copy on disk is from before the first failure. What the system has
	// now may be half of fishline's write, so it must not replace that copy.
	err = a.pointProxy(s, []int{port}, exists(a.proxyBackup()))
	if err == nil {
		log.Println("system proxy: taken over on try", f.tries+2)
		return
	}
	tries := f.tries + 1
	a.mu.Lock()
	if a.failed != nil {
		a.failed.tries, a.failed.wait = tries, 1<<tries-1
	}
	a.mu.Unlock()
	if firstLine(err.Error()) != why {
		log.Println("system proxy:", err)
	}
	if tries == proxyRetries {
		log.Println("system proxy: giving up after", tries+1, "tries:", why)
	}
}

// disableProxy puts back the system proxy enableProxy kept, or, with no
// copy kept, turns the proxies off. If ctx ends first the copy stays on
// disk, for the next launch to finish from.
func (a *App) disableProxy(ctx context.Context, port int) error {
	b, err := os.ReadFile(a.proxyBackup())
	var saved sysproxy.Saved
	if err != nil || json.Unmarshal(b, &saved) != nil {
		return osProxy.disable()
	}
	saved.TurnOffDead(func(host string, port int) bool { return osProxy.listening(ctx, host, port) })
	if err := osProxy.restore(ctx, saved); err != nil {
		if ctx.Err() != nil {
			return err // the copy stays on disk, for the next launch to finish from
		}
		// Never leave it pointing at FishLine, whatever else failed.
		var fallback error
		if cur, cerr := osProxy.check(port); cerr == nil && cur.Ours {
			fallback = osProxy.disable()
		}
		if fallback != nil {
			// It still points at a core that is gone, and the copy on disk
			// is the only way back to what the system had: keep it, and say
			// both failures rather than swallow the fallback's.
			return errors.Join(err, fallback)
		}
		a.dropProxyBackup()
		return err
	}
	a.dropProxyBackup()
	return nil
}

func (a *App) dropProxyBackup() { _ = os.Remove(a.proxyBackup()) }

