package main

// TUN & System Proxy priority and multi-client coexistence (e.g. v2rayN, Bettbox).
//
// Design goals:
//  1. Zero port collisions: when another proxy already holds MixedPort (7899) or
//     TUN's local DNS port (1053), FishLine automatically selects a free
//     fallback port and propagates it across config, system proxy, snapshot,
//     dev tools, and toolbox probes.
//  2. Zero Wintun adapter/subnet collisions on Windows: FishLine defaults its
//     Wintun device name to "FishLine" (avoiding Bettbox/Mihomo's default
//     "Meta") on a dedicated RFC 2544 subnet ("198.19.248.1/30") and pins its
//     Windows IP interface metric to 1 so its routes win priority.
//  3. Automatic System Proxy priority reclaim: when System Proxy is wanted and
//     another app (v2rayN/Bettbox) clears the system proxy (!cur.On) or exits
//     leaving a dead loopback proxy, FishLine immediately reclaims the OS
//     system proxy instead of staying stuck in "hijacked" forever.
//  4. Clean TUN-only takeover: when TUN is active with System Proxy off, a dead
//     loopback system proxy left behind by another app is cleared so browsers
//     route cleanly through FishLine's TUN rather than failing on a dead port.

import (
	"context"
	"fmt"
	"log"
	"net"
	"runtime"
	"strings"
	"time"

	"github.com/FFreshFish/FishLine/internal/core"
	"github.com/FFreshFish/FishLine/internal/settings"
	"github.com/FFreshFish/FishLine/internal/sysproxy"
)

const (
	defaultWindowsTunDevice = "FishLine"
	defaultWindowsTunInet4  = "198.19.248.1/30"

	fallbackMixedPortStart = 17899
	fallbackMixedPortCount = 32
	fallbackDNSPortStart   = 11053
	fallbackDNSPortCount   = 32

	reclaimCooldown = 3 * time.Second
)

// tunDeviceName returns the effective TUN interface name for s.
func (a *App) tunDeviceName(s settings.Settings) string {
	if s.TunDevice != "" {
		return s.TunDevice
	}
	if runtime.GOOS == "windows" && !onMobile {
		return defaultWindowsTunDevice
	}
	return ""
}

// effectiveMixedPort returns the live mixed port the core is bound to (or
// falls back to s.MixedPort before the first buildConfig).
func (a *App) effectiveMixedPort(s settings.Settings) int {
	if a != nil {
		if p := int(a.activeMixedPort.Load()); p > 0 {
			return p
		}
	}
	return s.MixedPort
}

// coreIsRunning reports whether this App currently has a running Mihomo core.
func (a *App) coreIsRunning() bool {
	return a != nil && a.core != nil && a.core.Status().State == core.Running
}

// tcpPortFree reports whether 127.0.0.1:port can be bound on TCP right now.
func tcpPortFree(port int) bool {
	if port <= 0 || port > 65535 {
		return false
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

// tcpAndUDPPortFree reports whether 127.0.0.1:port is free on both TCP and UDP.
func tcpAndUDPPortFree(port int) bool {
	if !tcpPortFree(port) {
		return false
	}
	pc, err := net.ListenPacket("udp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = pc.Close()
	return true
}

// resolveMixedPort picks s.MixedPort when available (or already held by our own
// running core), and otherwise selects a free coexistence port so another
// running client (Bettbox / v2rayN) never prevents FishLine from starting.
func (a *App) resolveMixedPort(s settings.Settings) int {
	want := s.MixedPort
	if want <= 0 {
		return want
	}
	running := a.coreIsRunning()
	bound := int(a.coreBoundMixed.Load())
	if running && bound == want {
		a.activeMixedPort.Store(int32(want))
		return want
	}
	if tcpPortFree(want) {
		a.activeMixedPort.Store(int32(want))
		return want
	}
	// Keep our existing fallback port across hot reloads when our core already holds it.
	if running && bound > 0 && bound != want {
		a.activeMixedPort.Store(int32(bound))
		return bound
	}
	// Another program occupies want: pick a deterministic free coexistence port.
	chosen := 0
	for p := fallbackMixedPortStart; p < fallbackMixedPortStart+fallbackMixedPortCount; p++ {
		if p != want && tcpPortFree(p) {
			chosen = p
			break
		}
	}
	if chosen == 0 {
		if p, err := core.FreePort(); err == nil && p > 0 {
			chosen = p
		}
	}
	if chosen == 0 {
		return want
	}
	if prev := int(a.activeMixedPort.Load()); prev != chosen {
		log.Printf("coexist: mixed-port %d is in use by another app, using %d instead", want, chosen)
		if a.mon != nil {
			a.mon.Note(fmt.Sprintf("fishline: port %d occupied by another proxy, switched to %d", want, chosen))
		}
	}
	a.activeMixedPort.Store(int32(chosen))
	return chosen
}

// resolveLocalDNSPort picks core.LocalDNSPort (1053) when free (or already held
// by our own running core), and otherwise selects a free TCP+UDP port so TUN
// DNS never collides with Bettbox/Clash/v2rayN.
func (a *App) resolveLocalDNSPort() int {
	want := core.LocalDNSPort
	if want <= 0 {
		want = 1053
	}
	running := a.coreIsRunning()
	bound := int(a.coreBoundDNS.Load())
	if running && bound == want {
		a.activeDNSPort.Store(int32(want))
		return want
	}
	if tcpAndUDPPortFree(want) {
		a.activeDNSPort.Store(int32(want))
		return want
	}
	if running && bound > 0 && bound != want {
		a.activeDNSPort.Store(int32(bound))
		return bound
	}
	chosen := 0
	for p := fallbackDNSPortStart; p < fallbackDNSPortStart+fallbackDNSPortCount; p++ {
		if p != want && tcpAndUDPPortFree(p) {
			chosen = p
			break
		}
	}
	if chosen == 0 {
		if p, err := core.FreePort(); err == nil && p > 0 {
			chosen = p
		}
	}
	if chosen == 0 {
		return want
	}
	if prev := int(a.activeDNSPort.Load()); prev != chosen {
		log.Printf("coexist: tun dns port %d is in use by another app, using %d instead", want, chosen)
		if a.mon != nil {
			a.mon.Note(fmt.Sprintf("fishline: tun dns port %d occupied, switched to %d", want, chosen))
		}
	}
	a.activeDNSPort.Store(int32(chosen))
	return chosen
}

// isLoopbackProxyHost reports whether host refers to the local machine
// (127.0.0.0/8, ::1, [::1], or localhost).
func isLoopbackProxyHost(host string) bool {
	h := strings.TrimSpace(strings.Trim(host, "[]"))
	return h != "" && isLoopbackHost(h)
}

// allowReclaimTick rate-limits background coexistence proxy adjustments.
func (a *App) allowReclaimTick() bool {
	now := time.Now().UnixNano()
	prev := a.lastReclaimAt.Load()
	if prev != 0 && time.Duration(now-prev) < reclaimCooldown {
		return false
	}
	return a.lastReclaimAt.CompareAndSwap(prev, now)
}

// maybeReclaimSystemProxy automatically reclaims the OS system proxy for
// FishLine when FishLine wants it, the core is up, and either:
//   - another proxy (e.g. v2rayN / Bettbox) cleared the system proxy (!cur.On), or
//   - another proxy left behind a dead loopback proxy (!listening).
//
// An actively listening foreign proxy is respected until the user clears it or
// explicitly clicks Retake, and OS write failures remain governed by retryWrite.
func (a *App) maybeReclaimSystemProxy(s settings.Settings, cur sysproxy.Status) (sysproxy.Status, bool) {
	if cur.Ours || !a.proxyWanted(s) || !coreUp(a) || a.isQuitting() {
		return cur, false
	}
	a.mu.Lock()
	hasErr := a.proxyErr != ""
	a.mu.Unlock()
	if hasErr {
		return cur, false
	}
	cleared := !cur.On
	deadLoopback := false
	if !cleared && isLoopbackProxyHost(cur.Host) && cur.Port > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
		deadLoopback = !osProxy.listening(ctx, cur.Host, cur.Port)
		cancel()
	}
	if !cleared && !deadLoopback {
		return cur, false
	}
	if !a.allowReclaimTick() {
		return cur, false
	}
	a.proxyMu.Lock()
	if a.isQuitting() {
		a.proxyMu.Unlock()
		return cur, false
	}
	// If the user cleared v2rayN/Bettbox's proxy (system proxy is now off),
	// drop any stale backup of that foreign proxy so turning FishLine off later
	// restores clean OFF instead of resurrecting the cleared proxy.
	if cleared {
		a.dropProxyBackup()
	}
	err := a.enableProxy(s)
	a.proxyMu.Unlock()
	if err != nil {
		log.Println("coexist: auto-reclaim system proxy:", err)
		return cur, false
	}
	reason := "cleared by another proxy"
	if deadLoopback {
		reason = fmt.Sprintf("stale dead loopback proxy %s:%d", cur.Host, cur.Port)
	}
	port := a.effectiveMixedPort(s)
	log.Printf("coexist: reclaimed system proxy -> 127.0.0.1:%d (%s)", port, reason)
	if a.mon != nil {
		a.mon.Note(fmt.Sprintf("fishline: reclaimed system proxy -> 127.0.0.1:%d (%s)", port, reason))
	}
	if next, cerr := osProxy.check(port); cerr == nil {
		return next, true
	}
	return cur, false
}

// clearDeadLoopbackProxy disables a dead loopback OS proxy left behind by
// another client (such as v2rayN or Bettbox) while FishLine TUN-only takeover
// is active, so browsers don't fail connecting to a dead 127.0.0.1 port.
// Caller holds proxyMu.
func (a *App) clearDeadLoopbackProxy(cur sysproxy.Status) {
	if !cur.On || cur.Ours || !isLoopbackProxyHost(cur.Host) || cur.Port <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	alive := osProxy.listening(ctx, cur.Host, cur.Port)
	cancel()
	if alive {
		return
	}
	if err := osProxy.disable(); err != nil {
		log.Println("coexist: clear dead loopback proxy for TUN:", err)
		return
	}
	log.Printf("coexist: cleared dead loopback system proxy %s:%d so TUN carries traffic", cur.Host, cur.Port)
	if a.mon != nil {
		a.mon.Note(fmt.Sprintf("fishline: cleared dead loopback proxy %s:%d for TUN", cur.Host, cur.Port))
	}
}

// maybeClearDeadLoopbackProxyForTun checks periodically in look() while TUN-only
// takeover is active so a closed v2rayN/Bettbox never leaves browsers stuck on
// a dead loopback proxy.
func (a *App) maybeClearDeadLoopbackProxyForTun(s settings.Settings) {
	if noSystemProxy || a.proxyWanted(s) || !a.takeoverOn(s) || !s.Tun || !coreUp(a) || a.isQuitting() {
		return
	}
	if !a.allowReclaimTick() {
		return
	}
	a.proxyMu.Lock()
	defer a.proxyMu.Unlock()
	if a.isQuitting() {
		return
	}
	if cur, err := osProxy.check(a.effectiveMixedPort(s)); err == nil {
		a.clearDeadLoopbackProxy(cur)
	}
}
