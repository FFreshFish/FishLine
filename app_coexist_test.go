package main

import (
	"context"
	"fmt"
	"net"
	"runtime"
	"strings"
	"testing"

	"github.com/FFreshFish/FishLine/internal/core"
	"github.com/FFreshFish/FishLine/internal/routes"
	"github.com/FFreshFish/FishLine/internal/settings"
	"github.com/FFreshFish/FishLine/internal/sysproxy"
)

func TestCoexistMixedPortFallback(t *testing.T) {
	// Occupy a local TCP port to simulate Bettbox / v2rayN holding MixedPort.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	occupied := ln.Addr().(*net.TCPAddr).Port

	a := &App{dataDir: t.TempDir()}
	s := settings.Defaults
	s.MixedPort = occupied

	got := a.resolveMixedPort(s)
	if got == occupied || got <= 0 {
		t.Fatalf("resolveMixedPort(%d) = %d, want free coexistence fallback port", occupied, got)
	}
	if eff := a.effectiveMixedPort(s); eff != got {
		t.Fatalf("effectiveMixedPort = %d, want %d", eff, got)
	}

	// Once the other app releases the port, FishLine prefers the configured port again.
	_ = ln.Close()
	a.activeMixedPort.Store(0)
	if free := a.resolveMixedPort(s); free != occupied {
		t.Fatalf("after release, resolveMixedPort(%d) = %d, want %d", occupied, free, occupied)
	}
}

func TestCoexistDNSPortFallbackAndCoreConfig(t *testing.T) {
	// Occupy a local TCP port and set core.LocalDNSPort to it to simulate
	// another Mihomo/Clash client holding 1053.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	occupied := ln.Addr().(*net.TCPAddr).Port

	prevDNS := core.LocalDNSPort
	core.LocalDNSPort = occupied
	defer func() { core.LocalDNSPort = prevDNS }()

	a := &App{dataDir: t.TempDir()}
	gotDNS := a.resolveLocalDNSPort()
	if gotDNS == occupied || gotDNS <= 0 {
		t.Fatalf("resolveLocalDNSPort() = %d, want free fallback != %d", gotDNS, occupied)
	}

	s := settings.Defaults
	opts := tunOptions(s, true)
	if runtime.GOOS == "windows" && opts.TunDevice != defaultWindowsTunDevice {
		t.Fatalf("Windows tunOptions default device = %q, want %q", opts.TunDevice, defaultWindowsTunDevice)
	}
	custom := s
	custom.TunDevice = "CustomTun"
	if co := tunOptions(custom, true); co.TunDevice != "CustomTun" {
		t.Fatalf("custom TunDevice overwritten: got %q", co.TunDevice)
	}

	cfgBytes, err := core.BuildConfig(core.Input{
		Routes:          routes.Template(),
		Mode:            "rule",
		MixedPort:       17899,
		LocalDNSPort:    gotDNS,
		TunInet4Address: defaultWindowsTunInet4,
		ProbePort:       17900,
		TestURL:         settings.Defaults.TestURL,
		Tun:             true,
		Options:         opts,
	})
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	cfg := string(cfgBytes)
	wantListen := fmt.Sprintf("127.0.0.1:%d", gotDNS)
	if !strings.Contains(cfg, wantListen) {
		t.Errorf("config missing fallback dns listen %q:\n%s", wantListen, cfg)
	}
	if !strings.Contains(cfg, defaultWindowsTunInet4) {
		t.Errorf("config missing dedicated Windows TUN subnet %q:\n%s", defaultWindowsTunInet4, cfg)
	}
	if runtime.GOOS == "windows" && !strings.Contains(cfg, "device: "+defaultWindowsTunDevice) {
		t.Errorf("config missing dedicated Windows TUN device %q:\n%s", defaultWindowsTunDevice, cfg)
	}
}

func TestCoexistAutoReclaimClearedSystemProxy(t *testing.T) {
	a := retakeApp(t)
	savedCoreUp := coreUp
	coreUp = func(*App) bool { return true }
	t.Cleanup(func() { coreUp = savedCoreUp })

	// Pretend v2rayN was previously saved in backup, then user cleared v2rayN's proxy.
	writeBackup(t, a, lanProxy("127.0.0.1", 10809, true))

	port := a.effectiveMixedPort(a.settings.Get())
	enabled := 0
	var cur sysproxy.Status // On: false, Ours: false (user cleared v2rayN/Bettbox proxy)
	osProxy.snapshot = func() (sysproxy.Saved, error) { return lanProxy("", 0, false), nil }
	osProxy.enable = func(host string, p int, _ []string) error {
		if host != "127.0.0.1" || p != port {
			t.Errorf("reclaim enabled %s:%d, want 127.0.0.1:%d", host, p, port)
		}
		enabled++
		cur = sysproxy.Status{On: true, Ours: true, Host: host, Port: p}
		return nil
	}
	osProxy.check = func(int) (sysproxy.Status, error) { return cur, nil }

	next, reclaimed := a.maybeReclaimSystemProxy(a.settings.Get(), cur)
	if !reclaimed || !next.Ours || enabled != 1 {
		t.Fatalf("expected immediate reclaim when cleared: reclaimed=%v next=%+v enabled=%d", reclaimed, next, enabled)
	}
	// Backup must now hold the clean OFF state rather than resurrecting old v2rayN 10809.
	if bk := readBackup(t, a); bk.Services[0].Web.On || bk.Services[0].Web.Port == 10809 {
		t.Fatalf("stale foreign proxy remained in backup: %+v", bk)
	}
}

func TestCoexistAutoReclaimDeadVsActiveForeignProxy(t *testing.T) {
	a := retakeApp(t)
	savedCoreUp := coreUp
	coreUp = func(*App) bool { return true }
	t.Cleanup(func() { coreUp = savedCoreUp })

	port := a.effectiveMixedPort(a.settings.Get())
	enabled := 0
	activeListening := true
	cur := sysproxy.Status{On: true, Ours: false, Host: "127.0.0.1", Port: 10809}

	osProxy.snapshot = func() (sysproxy.Saved, error) { return lanProxy("127.0.0.1", 10809, true), nil }
	osProxy.listening = func(context.Context, string, int) bool { return activeListening }
	osProxy.enable = func(host string, p int, _ []string) error {
		enabled++
		cur = sysproxy.Status{On: true, Ours: true, Host: host, Port: p}
		return nil
	}
	osProxy.check = func(int) (sysproxy.Status, error) { return cur, nil }

	// While v2rayN is actively listening, FishLine respects coexistence and does not fight it.
	if _, reclaimed := a.maybeReclaimSystemProxy(a.settings.Get(), cur); reclaimed || enabled != 0 {
		t.Fatalf("should not overwrite actively listening foreign proxy: reclaimed=%v enabled=%d", reclaimed, enabled)
	}

	// Once v2rayN stops/exits leaving a dead loopback proxy, FishLine immediately reclaims it.
	activeListening = false
	next, reclaimed := a.maybeReclaimSystemProxy(a.settings.Get(), cur)
	if !reclaimed || !next.Ours || enabled != 1 || next.Port != port {
		t.Fatalf("expected reclaim of dead loopback proxy: reclaimed=%v next=%+v enabled=%d", reclaimed, next, enabled)
	}
}

func TestCoexistTunClearsDeadLoopbackProxyOnly(t *testing.T) {
	a := retakeApp(t)
	savedCoreUp := coreUp
	coreUp = func(*App) bool { return true }
	t.Cleanup(func() { coreUp = savedCoreUp })

	// Switch to TUN-only takeover (SystemProxy off, Tun on).
	if _, err := a.settings.Update(func(s *settings.Settings) {
		s.SystemProxy = false
		s.Tun = true
		s.Paused = false
	}); err != nil {
		t.Fatal(err)
	}

	disabled := 0
	foreignAlive := true
	foreign := sysproxy.Status{On: true, Ours: false, Host: "127.0.0.1", Port: 7890}
	osProxy.check = func(int) (sysproxy.Status, error) { return foreign, nil }
	osProxy.listening = func(context.Context, string, int) bool { return foreignAlive }
	osProxy.disable = func() error { disabled++; return nil }

	// Active foreign proxy is untouched.
	a.maybeClearDeadLoopbackProxyForTun(a.settings.Get())
	if disabled != 0 {
		t.Fatalf("active foreign proxy was disabled under TUN-only mode")
	}

	// Dead foreign loopback proxy is cleared so browsers route cleanly into FishLine TUN.
	a.lastReclaimAt.Store(0)
	foreignAlive = false
	a.maybeClearDeadLoopbackProxyForTun(a.settings.Get())
	if disabled != 1 {
		t.Fatalf("expected dead loopback proxy to be cleared under TUN-only mode, disabled=%d", disabled)
	}
}
