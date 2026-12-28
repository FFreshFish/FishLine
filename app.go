package main

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"maps"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
	"github.com/egoist/mygo/ui"

	"github.com/FFreshFish/FishLine/internal/asn"
	"github.com/FFreshFish/FishLine/internal/core"
	"github.com/FFreshFish/FishLine/internal/gateway"
	"github.com/FFreshFish/FishLine/internal/geodata"
	"github.com/FFreshFish/FishLine/internal/i18n"
	"github.com/FFreshFish/FishLine/internal/locate"
	"github.com/FFreshFish/FishLine/internal/mihomo"
	"github.com/FFreshFish/FishLine/internal/monitor"
	"github.com/FFreshFish/FishLine/internal/pack"
	"github.com/FFreshFish/FishLine/internal/procinfo"
	"github.com/FFreshFish/FishLine/internal/provider"
	"github.com/FFreshFish/FishLine/internal/routes"
	"github.com/FFreshFish/FishLine/internal/ruleset"
	"github.com/FFreshFish/FishLine/internal/settings"
	"github.com/FFreshFish/FishLine/internal/speed"
	"github.com/FFreshFish/FishLine/internal/sysproxy"
	"github.com/FFreshFish/FishLine/internal/tun"
)

// App ties the core, the stores, the monitors and the window together.
type App struct {
	dataDir   string
	settings  *settings.Store
	providers *provider.Store
	ruleSets  *ruleset.Store
	packs     *pack.Store // installed service packs (app_packs.go)
	core      *core.Manager
	mon       *monitor.Monitor
	revive    *reviver   // starts a core that quit by itself
	auto      gwAuto     // the gateway handing out addresses
	devs      devices    // the devices that use the gateway
	proc      processing // 请求处理 (app_process.go)
	shop      shop       // what the App Store sells (app_store.go)
	loc       *locate.Locator
	http      *http.Client
	coreBin   string                        // the bundled core
	tunBin    string                        // the copy TUN runs: setuid, or on Windows started elevated
	refusals  atomic.Pointer[core.Refusals] // the last config's, nil for an imported one (whyRefused)
	tunStale  atomic.Bool                   // tunBin is another version than coreBin
	// tunFault is why the core at tunBin did not start; while it is set
	// the bundled core runs in its place, with TUN out of its config.
	tunFault  atomic.Pointer[string]
	tunAsking atomic.Bool // Windows' UAC prompt for TUN's core waits for an answer (tunPrompt)
	lockFell  atomic.Bool // the exit lock's fallback to the system proxy, as refresh last found it
	tunUp     tunUpProbe  // whether the core's TUN device is up, as last asked (app_tun.go); under mu
	probePort    int
	selfProxyURL atomic.Pointer[string] // authenticated loopback proxy URL set by lockCore on Android
	// Multi-client coexistence (app_coexist.go): live resolved ports & proxy reclaim clock.
	activeMixedPort atomic.Int32
	activeDNSPort   atomic.Int32
	coreBoundMixed  atomic.Int32
	coreBoundDNS    atomic.Int32
	lastReclaimAt   atomic.Int64
	gw              *gateway.Gateway
	// tunFirewall is whether a firewall that may drop what comes back on
	// the TUN device was on at the last look (probeTunDNS).
	tunFirewall atomic.Bool
	// handingOver: the quit under way is a restart for an update, which
	// leaves the core running for the new version (app_handover.go).
	handingOver atomic.Bool

	setMu     sync.Mutex // serialises updateSettings
	routesMu  sync.Mutex // guards the two below: see routes
	routesNow []routes.Route
	imp       importedCache // the routing of a provider's own config, if in use
	routesAt  uint64
	// proxyMu is held while the system proxy changes, so that quitting
	// waits for a change under way instead of being undone by it.
	proxyMu sync.Mutex
	// dnsMu is held while the system's DNS servers change, as proxyMu is.
	dnsMu sync.Mutex
	// dnsErr is why they could not be pointed into TUN, and dnsHeld since
	// when they are.
	dnsErr  atomic.Pointer[string]
	dnsHeld atomic.Pointer[time.Time]
	// proxyAdmin and dnsAdmin say that the last failure of each was the
	// Mac asking for an administrator: the status then offers the
	// authorization in place of another try (issue 189).
	proxyAdmin, dnsAdmin atomic.Bool
	// clash is whether clash:// links come to FishLine (app_clashlinks.go).
	clash clashLinks
	// openAtLogin is whether FishLine is a login item, as last read.
	openAtLogin bool
	// loginNeedsAdmin: Windows won't start it at login, for the program is
	// marked to run as administrator (login_layers.go).
	loginNeedsAdmin bool
	mu              sync.Mutex
	pending         map[string]bool
	locating        map[string]bool
	sys             sysproxy.Status
	proxyErr        string       // why the last try to take the system proxy failed
	failed          *failedWrite // that try, if the OS refused it: see retryWrite
	writtenLine     string       // what noteWritten last put in the log
	proxies         map[string]mihomo.Proxy
	provNodes       map[string][]string // provider id → node names, in the provider's order
	// testStops end the providers' tests that run now, by provider id.
	testStops map[string]func()
	// nodesSig is the names /proxies had when provNodes was read, from
	// nodesAt on: the providers' lists are read again when they change.
	nodesSig uint64
	nodesAt  time.Time
	// reading is held while a refresh reads the core and keeps what it
	// read: of two at once, one could keep its older list over the other's.
	reading sync.Mutex
	reads   coreReads
	// groups is the core's answer proxies was made of, beside the nodes, and
	// groupsSig its nodeSig; listed, what the lists of nodes were made of.
	groups    map[string]mihomo.Proxy
	groupsSig uint64
	listed    nodeLists
	// impWaiting is what the config in use has the core download and the
	// core does not have yet, as of nodesAt.
	impWaiting importedWaiting
	// nodeHome is the core's provider each node is in, by the node's name:
	// where a test of it is asked for. Replaced, never changed.
	nodeHome map[string]string
	// Every speed test goes through one of these: tests has the requests
	// through nodes, pinger the pings, sweeps the providers' own checks.
	tests          *speed.Queue[speed.Target]
	pinger, sweeps *speed.Queue[string]
	// refused tells the failed tests a site answered with a refusal from
	// the ones nothing answered, read off each refresh's node lists.
	refused speed.Refusals
	// carry holds the nodes' tests across a reload that changes only the
	// route groups: the core loses them with its old providers.
	carry speed.Carry
	// rechecks are the second tests asked for a route's node that failed
	// once, by what was tested (failureSure).
	rechecks map[speed.Target]recheck
	// viewing is what each window last drew, by window.
	viewing map[string]viewing
	// nodeProxies are the providers' nodes as last read. The maps below are
	// replaced, never changed, so a snapshot can hold on to them.
	nodeProxies map[string]mihomo.Proxy
	pings       map[string]pingResult
	bandwidth   map[string]bandwidthResult // each node's last download test, by node
	pingMu      sync.Mutex                 // guards pingEnv
	pingEnv     pingEnv
	names       nameChecks // lookups of failed nodes' server names (app_nodedns.go)
	views       nodeViews  // the nodes as the last snapshot showed them (app_nodeviews.go)
	you         *locate.Result
	lastNode    map[string]string // route id → node, to notice automatic switches
	switched    *switchNote
	journal     journal // 最近事件 (app_notes.go)
	shareDay    string
	routeBytes  map[string]int64 // today's download per route id
	groupSeen   map[string]int64 // the monitor's GroupBytes when last added in
	monCancel   context.CancelFunc
	lastHash    [32]byte   // of the last snapshot the interface was given, but for its nodes,
	lastNodes   []NodeView // which are these
	emitQueued  bool
	// win and ui are the interface: nil before start, in a daemon, and
	// while 轻量模式 has let it go (app_lightweight.go). open makes it, its
	// window hidden or shown: openWindow, set as the app starts with one, so
	// nil says the app has no interface at all.
	win  *mygo.Window
	ui   *UI
	open func(hidden bool)

	// picks are what the scheduled download tests chose, by route id, and
	// downloadTried when each was last started; downloading, that some are
	// running (runDueDownloads).
	picks         map[string]downloadPick
	downloadTried map[string]time.Time
	downloading   bool

	// winShown is whether the main window is shown, kept from its events
	// for goroutines that may not wait on the main thread to ask.
	winShown atomic.Bool
	// trayTrim releases baked canvases and trims process memory after all
	// desktop windows stay hidden in the tray for trayTrimAfter; in 轻量模式
	// it lets the whole interface go.
	trayTrim *time.Timer
	// showGen counts calls to showWindow, so a prompt does not hide a
	// window the user brought back while it waited for an answer.
	showGen atomic.Uint64
	// away is whether a phone's app is in the background (app_android.go):
	// its frames stop there, and so do the polls only the window needs,
	// while the VPN keeps the process running. Never set on desktops.
	away atomic.Bool
	// hk is the global shortcut that shows and hides it (app_hotkey.go).
	hk       hotkeyState
	tray     *mygo.Tray
	quitting bool
	quitOnce sync.Once
	leaving  bool // beforeQuit is running; main thread only
	lastTick Tick
	// The gateway as last measured, and what its last change said.
	gwProbe   gwProbe
	gwProbing bool
	gwErr     error
	gwAddr    netip.Addr // the LAN address the last config was built with (gatewayAddr)
	// Whether the system's DNS is pointed at TUN, as last asked (app_tun.go).
	tunDNS     tunDNSProbe
	tunDNSBusy bool
	upd        updateState
	// headless: no window, tray or main thread's loop (`fishline daemon`,
	// app_daemon.go). stop ends such a run.
	headless bool
	stop     chan struct{}
	// watchedAt is when a command last read the connections or the logs,
	// in Unix seconds: they are polled every second while one watches.
	watchedAt atomic.Int64
	// askedAt is when a tool last asked anything (looked).
	askedAt atomic.Int64
	dev     devState
	tools   toolsState
}

type switchNote struct {
	route, from, to string // route is the route's ID; from and to are the core's node names
	at              time.Time
}

// switchShow is how long the news line says a switch. It is news, not a state:
// the route has already moved, and the line must not keep the title bar for as
// long as the node it left stays down.
const switchShow = time.Minute

func newApp() (*App, error) {
	data, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return nil, err
	}
	migrateData(data)
	migrateFlutter(data) // Android: the Flutter app's, which this one updates
	dropExports(data)
	fresh := !exists(filepath.Join(data, "settings.json"))
	st, err := settings.Open(data)
	if err != nil {
		return nil, err
	}
	if fresh && inContainer() {
		seedContainer(st, data)
	}
	i18n.Set(st.Get().Language)
	provDir := storeDir(data, "providers", runtime.GOOS)
	ps, err := provider.Open(provDir)
	if err != nil {
		return nil, err
	}
	ps.SetUserAgent(st.Get().SubscriptionUserAgent)
	ps.SetAgeKeys(st.Get().AgeSecretKeys)
	applyLowMemoryMode(st.Get().LowMemoryMode)
	sets, err := ruleset.Open(storeDir(data, "rulesets", runtime.GOOS))
	if err != nil {
		return nil, err
	}
	// The core reads none of a pack's files: its rules come in the config,
	// its rule sets are in the rule sets' directory.
	packs, err := pack.OpenStore(filepath.Join(data, "packs"))
	if err != nil {
		return nil, err
	}
	bin := bundledCore()
	tun.CoreDir = filepath.Join(data, "core") // where the core runs, below
	tunBin := tun.Path(data, core.TunName(filepath.Base(bin)))
	if tun.RootCore() {
		tunBin = bin // root's child has TUN's rights already: no copy
	}
	run, stale := startBin(st.Get(), bin, tunBin, tun.AsksEachStart, tun.Installed, tun.Stale)
	cm, err := core.New(run, tun.CoreDir)
	if err != nil {
		return nil, err
	}
	cm.Spawn = func(b string) (core.Process, error) { return spawnTun(b, bin) }
	if tun.AsksEachStart {
		// Windows makes the copy from the bundled core as it starts it, so
		// until then the bundled one stands for it.
		cm.Source = func(b string) string {
			if b == tunBin {
				return bin
			}
			return b
		}
	}
	// By the copy TUN runs on whatever the next start runs: on Windows a
	// core left running elevated is not the app's to end as a process
	// (tun.Attach), also when it is replaced.
	cm.Attach = func(pid int) core.Process { return attachTun(tunBin, pid) }
	probe, err := core.FreePort()
	if err != nil {
		return nil, err
	}
	a := &App{
		dataDir: data, settings: st, providers: ps, ruleSets: sets, packs: packs, core: cm,
		mon:  monitor.New(filepath.Join(data, "stats.json")),
		loc:  locate.New(filepath.Join(data, "locations.json")),
		http: &http.Client{Transport: directWhenProxyIsDown(netproxy.Transport())}, coreBin: bin, tunBin: tunBin, probePort: probe,
		pending: map[string]bool{}, locating: map[string]bool{}, proxies: map[string]mihomo.Proxy{},
		provNodes: map[string][]string{}, lastNode: map[string]string{}, routeBytes: map[string]int64{},
		gw: gateway.New(osGateway(), filepath.Join(data, "gateway-before.json")),
	}
	ps.Vet = a.vetUpdate
	platformSetup(a)
	a.openShop()
	a.startProcessing()
	a.startSpeed()
	a.loadDownloadPicks()
	a.tunStale.Store(stale)
	cm.SafePaths = []string{provDir, sets.Dir()} // for a core that is the app's child; see storeDir
	a.usePacks()
	a.keepPacks()
	a.keepRuleSets()
	a.mon.SkipGroup = core.ProbeGroup // the location probe's own traffic
	a.mon.FindProcess = procinfo.New().Find
	a.mon.Why = a.whyRefused
	a.mon.Mine = gateway.LocalAddrs
	a.mon.Every = a.pollEvery
	a.devs.path = filepath.Join(data, "gateway-devices.json")
	nets := asn.New(filepath.Join(data, "ASN.mmdb"), a.http)
	nets.OnLoad = func() {
		a.loc.Learned()
		a.emit()
	}
	a.loc.Network = func(ip string) (uint32, string, bool) {
		n, ok := nets.Lookup(ip)
		return n.Number, n.Org, ok
	}
	a.revive = &reviver{state: func() core.State { return cm.Status().State }, quitting: a.isQuitting, apply: a.applyConfig, sleep: time.Sleep}
	cm.OnStatus = func(s core.Status) { a.onCoreStatus(s) }
	cm.OnListenError = func() { a.emit() }
	cm.ProbeTurn = a.loc.Hold
	cm.OnLoaded = func() { go a.coreLoaded() }
	cm.OnLog = a.mon.Feed // the log of a core Spawn started: see onCoreStatus
	a.mon.OnTick(a.onTick)
	a.askShop()
	return a, nil
}

// storeDir is where the files of one kind ("providers", "rulesets") are
// kept, which the core's config names. mihomo reads nothing outside its
// own directory unless a SAFE_PATHS variable allows it, and only a core
// that is the app's child can be given one. On Windows the core TUN runs
// on is started elevated, through a UAC prompt, with the user's own
// environment and none of the app's, so there the files live inside the
// core's directory, and what an earlier version kept beside it is moved
// in once. A move that fails (a file in use) leaves the files where they
// were, for the next start to try again. On iOS the core runs in the VPN's
// tunnel, which the app can't give an environment either (app_ios.go).
func storeDir(data, name, goos string) string {
	old := filepath.Join(data, name)
	if goos != "windows" && goos != "ios" {
		return old
	}
	dir := filepath.Join(data, "core", name)
	if _, err := os.Lstat(dir); err == nil {
		return dir
	}
	if _, err := os.Lstat(old); err != nil {
		return dir // nothing to move
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err == nil {
		err = os.Rename(old, dir)
		if err == nil {
			return dir
		}
		log.Printf("moving %s into the core's directory: %v", old, err)
	}
	return old
}

// bundledCore finds mihomo: $FISHLINE_CORE, else the file core.BinName in bin
// among the resources.
func bundledCore() string {
	if p := os.Getenv("FISHLINE_CORE"); p != "" {
		return p
	}
	if p := platformCore(); p != "" {
		return p
	}
	name := core.BinName
	dir, _ := mygo.App.Path(mygo.PathResources)
	if p := filepath.Join(dir, "bin", name); exists(p) {
		return p
	}
	return filepath.Join(dir, runtime.GOOS+"-"+runtime.GOARCH, "bin", name)
}

// bundledFonts are the faces shipped in resources/fonts, each beside its
// license, as the licenses require, under one family each, since the skins'
// (skins.go) files name themselves by weight ("Jost* Semi"). The interface
// face (ui.go's sans), Raise Sans, ships with Windows and Linux alone, in
// resources/windows and resources/linux: a Mac has PingFang, whose Chinese
// is of the same design, and the app is 4 MB smaller without it.
var bundledFonts = []struct{ file, family, license string }{
	{"RaiseSans.ttf", "Raise Sans", "Raise Sans License.txt"},
	{"Jost-500-Medium.ttf", "Jost", "Jost License.txt"},
	{"Jost-600-Semi.ttf", "Jost", "Jost License.txt"},
	{"Jost-700-Bold.ttf", "Jost", "Jost License.txt"},
	{"IBMPlexMono-Regular.ttf", "IBM Plex Mono", "IBM Plex Mono License.txt"},
	{"IBMPlexMono-Medium.ttf", "IBM Plex Mono", "IBM Plex Mono License.txt"},
	{"IBMPlexMono-SemiBold.ttf", "IBM Plex Mono", "IBM Plex Mono License.txt"},
	{"IBMPlexMono-Bold.ttf", "IBM Plex Mono", "IBM Plex Mono License.txt"},
}

// registerFonts adds the bundled faces this platform has: a built app finds
// them all in fonts, where its platform's directory is merged, and a run
// from the source the platform's own in resources/<GOOS>/fonts.
func registerFonts() {
	res, _ := mygo.App.Path(mygo.PathResources)
	for _, f := range bundledFonts {
		p := fontPath(res, f.file)
		if p == "" {
			continue // Raise Sans on a Mac
		}
		b, err := os.ReadFile(p)
		if err == nil {
			err = ui.RegisterFont(b, f.family)
		}
		if err != nil {
			log.Println("font:", err)
		}
	}
}

// fontPath is where the bundled font file is among the resources res, or ""
// when this platform has none.
func fontPath(res, file string) string {
	for _, p := range []string{filepath.Join(res, "fonts", file), filepath.Join(res, runtime.GOOS, "fonts", file)} {
		if exists(p) {
			return p
		}
	}
	return ""
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// copyGeo puts the bundled rule data next to the core's config once.
func (a *App) copyGeo() {
	res, _ := mygo.App.Path(mygo.PathResources)
	for _, f := range []string{geodata.SiteFile, geodata.IPFile} {
		dst := filepath.Join(a.core.Dir, f)
		if exists(dst) {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(res, "geo", f)); err == nil {
			_ = os.WriteFile(dst, b, 0o644)
		}
	}
}

// ---- Lifecycle ----

func (a *App) start() {
	a.loadSkins() // before anything is drawn, or the settings are next checked
	// Here, not in newApp: SetSource waits for the main thread, which a
	// test's goroutine has no loop on.
	mygo.Theme.SetSource(mygo.ThemeSource(appearanceOf(a.settings.Get())))
	registerFonts()
	a.openAtLogin = mygo.App.OpenAtLogin()
	a.loginNeedsAdmin = loginNeedsAdmin()
	a.lookClashLinks()
	a.upd.notify = a.emit
	a.loadUpdateOutcome(mygo.App.Version())
	a.startInterface(a.settings.Get().StartHidden && mygo.App.WasOpenedAtLogin())
	startSkinDev()
	if desktopServices() { // a phone has no tray: mygo would only log that it can't
		a.setupTray()
	}
	a.startHotkey()
	a.copyGeo()
	geodata.Use(a.core.Dir)
	tun.OnPrompt = a.tunPrompt
	go func() {
		tun.EndOldTasks(a.tunBin) // Windows: what an earlier version's task still runs
		a.takeOverCore()          // the core the last version left, if it left one
		a.detectDev(2 * time.Second)
		if err := a.applyConfig(); err != nil {
			log.Println("core:", err)
		}
	}()
	go a.loop()
	platformStart(a) // Android: the tile, the notification, the VPN coming back
	go a.updateLoop()
	go a.webdavLoop()
	go a.devLoop()
	go a.refreshTools()
	go a.probeSources()
	go a.debugDriver()
	a.startMCP()
	a.startCLI()
	a.startNearby()
}

// startInterface opens the main window as the app starts, or keeps it
// hidden in the menu bar; in 轻量模式 a hidden one is not made until it is
// asked for.
func (a *App) startInterface(hidden bool) {
	a.mu.Lock()
	a.open = a.openWindow
	a.mu.Unlock()
	if hidden && a.lightweight() {
		a.syncDock()
		return
	}
	a.open(hidden)
}

// openWindow makes the interface, its window hidden or shown. On the main
// thread.
func (a *App) openWindow(hidden bool) {
	u := newUI(a)
	// Before the window, so that its first frame already knows what there
	// is: nothing to list opens on the first-run screen.
	u.setSnapshot(a.snapshot())
	u.setup.on.Set(len(u.snap.Peek().Providers) == 0)
	u.tick.Set(a.tick())
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: "FishLine", Width: 1060, Height: 760, MinWidth: 960, MinHeight: 660,
		TitleBarStyle: mygo.TitleBarHidden, StateKey: "main",
		// The title bar is then as tall as the controls plus twice Y, and
		// they sit in its middle: with 14pt buttons, 50, as ui.go's
		// titleBar, so they line up with the tabs.
		TrafficLightPosition: &mygo.Point{X: 18, Y: 18},
		// The same 50 for the controls Windows and Linux put at the top
		// corner: left at their own height (32 on Windows) they sit above
		// the middle of the bar, higher than the tabs and 设置.
		TitleBarHeight:  50,
		BackgroundColor: "light-dark(#f6f4ef, #171615)",
		Content:         ui.View(u.view),
		// Opened at login, FishLine can stay in the menu bar.
		Hidden: hidden,
	})
	u.win = win
	skinsUI.Store(u)
	// Files dropped on the window: a .fishline backup (with its password, if it
	// has one) or a Clash config / node list.
	win.OnFileDrop(func(e *mygo.FileDropEvent) {
		if u := a.uiRef(); u != nil {
			u.dropFiles(e.Paths)
		}
	})
	a.mu.Lock()
	a.ui = u
	a.mu.Unlock()
	win.OnClose(func(e *mygo.CloseEvent) {
		a.mu.Lock()
		q := a.quitting
		a.mu.Unlock()
		if !q { // closing keeps FishLine in the menu bar
			e.PreventDefault()
			win.Hide()
		}
	})
	// The Dock icon is there while a window is: hidden, FishLine lives in
	// the menu bar alone.
	win.OnShow(func() { a.winShown.Store(true); a.cancelTrayTrim(); a.mon.Wake(); a.syncDock(); go a.catchUp() })
	win.OnHide(func() { a.winShown.Store(false); a.armTrayTrim(); a.syncDock() })
	a.winShown.Store(!hidden)
	a.mu.Lock()
	a.win = win
	a.mu.Unlock()
	if hidden {
		a.armTrayTrim()
	}
	a.syncDock()
}

// trayTrimAfter is how long all desktop windows stay hidden in the tray
// before FishLine drops baked skin canvases and trims OS memory. Runs shortly
// after MyGo's hidden GPU/atlas reclaim (5 s) so freed buffers are returned
// together in one pass.
var trayTrimAfter = 6 * time.Second

func (a *App) armTrayTrim() {
	a.mu.Lock()
	if a.trayTrim != nil {
		a.trayTrim.Stop()
	}
	a.trayTrim = time.AfterFunc(trayTrimAfter, a.runTrayTrim)
	a.mu.Unlock()
}

func (a *App) cancelTrayTrim() {
	a.mu.Lock()
	if a.trayTrim != nil {
		a.trayTrim.Stop()
		a.trayTrim = nil
	}
	a.mu.Unlock()
}

func (a *App) runTrayTrim() {
	if a.winShown.Load() {
		return
	}
	a.mu.Lock()
	win, u, q := a.win, a.ui, a.quitting
	a.trayTrim = nil
	a.mu.Unlock()
	if q || a.winShown.Load() {
		return
	}
	if a.lightweight() {
		var released, held bool
		mygo.RunOnMain(func() { released, held = a.releaseInterface() })
		switch {
		case released:
			trimProcessMemory()
		case held:
			a.armTrayTrim()
		}
		return
	}
	if u != nil && (u.set.win.Load() != nil || u.clog.win.Load() != nil) {
		return
	}
	if win != nil {
		done := make(chan struct{})
		win.Update(func() {
			defer close(done)
			if !a.winShown.Load() {
				clearBakes()
			}
		})
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	}
	if !a.winShown.Load() {
		trimProcessMemory()
	}
}

// syncDock shows the Dock icon while the main or settings window is
// open, and hides it otherwise. On the main thread.
func (a *App) syncDock() {
	if runtime.GOOS != "darwin" {
		return
	}
	a.mu.Lock()
	win, u := a.win, a.ui
	a.mu.Unlock()
	open := win != nil && win.IsVisible()
	if u != nil && (u.set.win.Load() != nil || u.clog.win.Load() != nil) {
		open = true
	}
	want := mygo.ActivationPolicyAccessory
	if open {
		want = mygo.ActivationPolicyRegular
	}
	if mygo.App.ActivationPolicy() != want {
		mygo.App.SetActivationPolicy(want)
	}
}

// promptWindow is the part of the main window showing and tunPrompt need.
// Tests use a fake so they need no native window or running MyGo loop.
type promptWindow interface {
	Show()
	Focus()
	Hide()
	IsVisible() bool
	IsMinimized() bool
	FlashFrame(bool)
	NativeHandle() uintptr
}

// showWindow brings the main window to the front, made anew if 轻量模式 let
// it go. On the main thread.
func (a *App) showWindow() {
	a.interfaceUp()
	a.mu.Lock()
	win := a.win
	a.mu.Unlock()
	var w promptWindow
	if win != nil {
		w = win
	}
	a.showMainWindow(w, func() {
		// Back in the Dock before the window shows, so it comes to the
		// front with the menu bar.
		if runtime.GOOS == "darwin" {
			mygo.App.Dock.Show()
		}
	}, mygo.App.Focus)
}

// showMainWindow is the shared reopen operation. Its app-level hooks are
// parameters so tests can use a fake window without a running MyGo loop.
func (a *App) showMainWindow(win promptWindow, dock, focus func()) {
	a.showGen.Add(1)
	dock()
	if win != nil {
		win.Show()
		win.Focus()
	}
	focus()
}

// onSecondInstance runs when fishline is started again while it runs: the
// window is most likely hidden, and that start was to get it back. On the
// main thread. An app on its way out stays hidden.
func (a *App) onSecondInstance([]string, string) {
	if a.leaving || a.isQuitting() {
		return
	}
	a.showWindow()
}

// onReopen is how macOS starts fishline again while it runs: Finder, Launchpad
// and `open` ask the running app to reopen instead of starting a second
// one, so onSecondInstance never hears of it. visible says whether a window
// of the app is on the screen: with one there, or on its way out, the app
// is left as it is. On the main thread.
func (a *App) onReopen(visible bool) {
	if visible || !desktopServices() || !a.hasGUI() || a.leaving || a.isQuitting() {
		return
	}
	a.showWindow()
}

func (a *App) uiRef() *UI {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ui
}

// pollEvery is how often the monitor reads the core's connections: every
// second while the window or the menu bar panel shows them, every 2 s
// while only the menu bar icon shows the rates (Settings.TraySpeed), every
// 5 s otherwise. The totals stay exact, as they are the core's own
// counters; what goes is the rates' detail and connections too short to
// be seen.
func (a *App) pollEvery() time.Duration {
	if a.shown() {
		return time.Second
	}
	if time.Now().Unix()-a.watchedAt.Load() < 5 {
		return time.Second
	}
	// A phone has no menu bar to show the rates in.
	if st := a.settings.Get(); desktopServices() && st.TraySpeed && (a.takeoverOn(st) || trafficNow(a.tick())) {
		return traySpeedEvery
	}
	return 5 * time.Second
}

// nodeSig tells apart the sets of names in px, and of the nodes its groups
// can use.
func nodeSig(px map[string]mihomo.Proxy) uint64 {
	names := slices.Sorted(maps.Keys(px))
	h := fnv.New64a()
	for _, n := range names {
		h.Write([]byte(n))
		h.Write([]byte{0})
		for _, m := range px[n].All {
			h.Write([]byte(m))
			h.Write([]byte{0})
		}
	}
	return h.Sum64()
}

// nodeLists says what the nodes' lists (App.provNodes, nodeProxies and
// nodeHome) were made of: the core's providers, and how the routing in use
// counts them. While that is the same, so are they.
type nodeLists struct {
	of     map[string]mihomo.ProxyProvider // nil before the first, and when they are to be made again
	im     *core.Imported
	source string
	alone  bool // the source's routing, not under fishline's
}

func (l nodeLists) same(w nodeLists) bool {
	return l.of != nil && sameMap(l.of, w.of) && l.im == w.im && l.source == w.source && l.alone == w.alone
}

// addNodes puts the providers' nodes into px beside the groups.
func addNodes(px, nodes map[string]mihomo.Proxy) {
	for name, n := range nodes {
		if _, group := px[name]; !group {
			px[name] = n
		}
	}
}

// loop refreshes what the core and the OS say, and runs the periodic jobs.
func (a *App) loop() {
	fast := time.NewTicker(2 * time.Second)
	slow := time.NewTicker(10 * time.Minute)
	// due asks which subscriptions are due, often enough that one set to
	// half an hour updates about then; asking reads nothing from disk.
	due := time.NewTicker(time.Minute)
	defer fast.Stop()
	defer slow.Stop()
	defer due.Stop()
	a.refresh()
	last := time.Now()
	for {
		select {
		case <-fast.C:
			// In a phone's background nothing shows what a refresh reads:
			// the jobs it runs (scheduled downloads, the lock's fallback)
			// still come, less often. Coming back refreshes at once
			// (setAway).
			if a.away.Load() && time.Since(last) < awayRefreshEvery {
				continue
			}
			last = time.Now()
			a.look(a.coreDue(last))
		case <-due.C:
			a.autoUpdateProviders(time.Now())
		case <-slow.C:
			a.autoUpdateRuleSets()
			a.autoUpdatePacks()
			a.locateExits(false)
		}
	}
}

// awayRefreshEvery is how often loop refreshes while a phone's app is in
// the background.
const awayRefreshEvery = 30 * time.Second

// setAway follows a phone's app into the background and back (Power's
// suspend and resume, app_android.go). Away, the window counts as hidden,
// so the monitor polls as for a hidden window and the window's own tests
// stop; back, everything is read at once rather than at the next turn.
func (a *App) setAway(away bool) {
	if a.away.Swap(away) == away {
		return
	}
	a.winShown.Store(!away)
	if !away {
		a.trustMayHaveChanged() // back from the system's settings, perhaps
		a.mon.Wake()
		go a.refresh()
	}
}

// nodesEvery is how often the providers' lists are read when nothing asks,
// and half as often when nobody looks.
const nodesEvery = 15 * time.Second

// refresh reads what the core and the OS say now, after a change or for one
// who looks.
func (a *App) refresh() {
	a.mu.Lock()
	a.reads.moved = time.Now()
	a.mu.Unlock()
	a.look(true)
}

// look is refresh for the loop's turns: readCore says whether the core is
// read as well, or only the OS (coreDue).
func (a *App) look(readCore bool) {
	a.probeSoon()
	a.probeTrust()
	a.probeTunUp()
	a.probeTunDNS()
	// The system proxy is judged only while it is wanted: otherwise no
	// scutil every 2 s for nothing.
	st := a.settings.Get()
	// The lock's fallback follows TUN as it is, which no setting tells of:
	// the system proxy is taken when TUN is lost and given back when it
	// carries again. A core between two runs has said nothing yet.
	if cs := a.core.Status(); cs.State == core.Running || cs.State == core.Failed {
		if fb := a.lockFallback(st, cs); a.lockFell.Swap(fb) != fb {
			a.applySystemProxy()
		}
	}
	if a.proxyWanted(st) {
		if s, err := osProxy.check(a.effectiveMixedPort(st)); err == nil {
			if !s.Ours {
				if next, ok := a.maybeReclaimSystemProxy(st, s); ok {
					s = next
				}
			}
			a.mu.Lock()
			a.sys = s
			if s.Ours {
				a.proxyErr = ""
				a.proxyAdmin.Store(false)
			}
			a.mu.Unlock()
		}
	} else if a.takeoverOn(st) && st.Tun {
		a.maybeClearDeadLoopbackProxyForTun(st)
	}
	if c, err := a.core.Client(); err == nil && readCore {
		a.reading.Lock()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		px, err := a.core.Groups(ctx)
		// While the core loads a config its groups wait (Groups), and its
		// providers say what has not come down yet.
		loading := errors.Is(err, core.ErrLoading)
		if loading {
			err = nil
		}
		// /proxies has the groups only. The nodes, and so their tests, are
		// in the providers' lists: read them when the names change or some
		// seconds on, since a big subscription makes a long answer.
		a.mu.Lock()
		nodes, known, homes, listed := a.provNodes, a.nodeProxies, a.nodeHome, a.listed
		all, waiting := a.proxies, a.impWaiting
		sig, listSig, listAt := a.groupsSig, a.nodesSig, a.nodesAt
		same := all != nil && sameMap(px, a.groups) // the core says what it did the last time, and all is made of it
		a.mu.Unlock()
		if !same {
			sig = nodeSig(px)
		}
		every := nodesEvery
		if !a.looked() {
			every *= 2
		}
		stale := loading || sig != listSig || time.Since(listAt) > every
		if stale {
			a.mu.Lock()
			a.nodesAt = time.Now() // before it reads: a result that comes meanwhile asks for another
			a.mu.Unlock()
		}
		if err == nil && stale {
			var pp map[string]mihomo.ProxyProvider
			if loading {
				pp, err = sourceProviders(ctx, c, a.sourceRouting(a.settings.Get()))
			} else {
				pp, err = a.core.Providers(ctx)
			}
			if err == nil {
				st := a.settings.Get()
				im, source := a.sourceRouting(st), routingSource(st)
				now := nodeLists{of: pp, im: im, source: source, alone: st.ImportedRouting != ""}
				subs := waiting.subs
				waiting = importedWaiting{}
				if im != nil && len(im.RuleProviders) > 0 {
					if rp, err := c.RuleProviders(ctx); err == nil {
						for name := range im.RuleProviders {
							if p, ok := rp[name]; ok && p.RuleCount == 0 {
								waiting.sets = append(waiting.sets, name)
							}
						}
						slices.Sort(waiting.sets)
					}
				}
				if now.same(listed) {
					waiting.subs, pp = subs, nil // the lists made of it stand
				} else {
					nodes, known, homes = map[string][]string{}, map[string]mihomo.Proxy{}, map[string]string{}
					listed, same = now, false
				}
				for name, p := range pp {
					id, ok := strings.CutPrefix(name, "p-")
					if im != nil && slices.Contains(im.ProviderNames(), name) { // the nodes of a source's own provider count as its
						id, ok = source, true
						if !now.alone && core.Inline(im.ProxyProviders[name]) {
							// Listed already, as fishline's provider has them: only
							// their tests are for the config's groups.
							for _, n := range p.Proxies {
								known[n.Name] = n
							}
							continue
						}
						if len(p.Proxies) == 0 {
							waiting.subs = append(waiting.subs, name)
						}
					}
					if !ok {
						continue
					}
					for _, n := range p.Proxies {
						nodes[id] = append(nodes[id], n.Name)
						known[n.Name] = n
						homes[n.Name] = name
					}
				}
				if !loading && pp != nil {
					a.carry.Fill(known)
				}
			}
		}
		cancel()
		a.mu.Lock()
		a.reads.at, a.reads.skipped = time.Now(), false
		if err != nil || loading || !same {
			a.reads.moved = a.reads.at
		}
		a.mu.Unlock()
		if err == nil && loading {
			a.mu.Lock()
			slices.Sort(waiting.subs)
			a.impWaiting = waiting
			a.nodesAt = time.Time{}
			a.mu.Unlock()
			a.reading.Unlock()
		} else if err == nil {
			if !same {
				all = make(map[string]mihomo.Proxy, len(px)+len(known))
				maps.Copy(all, px)
				addNodes(all, known)
				a.refused.Note(all)
			}
			a.mu.Lock()
			a.proxies, a.provNodes, a.nodeProxies, a.nodeHome = all, nodes, known, homes
			a.groups, a.groupsSig, a.listed = px, sig, listed
			slices.Sort(waiting.subs)
			a.impWaiting = waiting
			if stale {
				a.nodesSig = sig
			}
			a.mu.Unlock()
			a.reading.Unlock()
			a.followDownloads(all)
			a.noticeSwitches()
			a.runDueDownloads()
			if stale {
				a.keepMeasured()
			}
		} else {
			a.mu.Lock()
			a.nodesAt = time.Time{}
			a.mu.Unlock()
			a.reading.Unlock()
		}
	} else if onIOS && a.core.Status().State == core.Stopped {
		a.listFileNodes()
	}
	a.noteChanges()
	a.emit()
}

// sourceProviders are the subscriptions of the config in use, im, each read
// by its name: the core's list of all its providers has the one it makes
// for GLOBAL, whose groups would pick their node as they are read, and
// while it loads a config that must wait (core.Manager.Groups).
func sourceProviders(ctx context.Context, c *mihomo.Client, im *core.Imported) (map[string]mihomo.ProxyProvider, error) {
	pp := map[string]mihomo.ProxyProvider{}
	if im == nil {
		return pp, nil
	}
	for _, name := range im.ProviderNames() {
		p, err := c.ProxyProvider(ctx, name)
		if err != nil {
			return nil, err
		}
		pp[name] = p
	}
	return pp, nil
}

// listFileNodes lists the nodes as the enabled providers' files have them,
// by the names the core gives them (core.NodeSep), while no core runs to
// list them: on iOS with the VPN off (core.ErrIdle), where every source
// said 0 节点 and 主控 还没有节点. What only a running core knows of a node
// (its kind, its tests, which a group has chosen) is not there. The files
// are read again when the providers change, not at every refresh.
func (a *App) listFileNodes() {
	list := a.providers.List()
	h := fnv.New64a()
	for _, p := range list {
		fmt.Fprintf(h, "%s\x00%v\x00%d\x00%d\x00", p.ID, p.Enabled, p.UpdatedAt.UnixNano(), len(p.Hidden))
	}
	sig := h.Sum64()
	a.mu.Lock()
	same := a.proxies != nil && a.nodesSig == sig
	a.mu.Unlock()
	if same {
		return
	}
	nodes, known := map[string][]string{}, map[string]mihomo.Proxy{}
	for _, p := range list {
		if !p.Enabled {
			continue
		}
		for _, n := range a.providers.Names(p.ID) {
			full := n + core.NodeSep + p.ID
			nodes[p.ID] = append(nodes[p.ID], full)
			known[full] = mihomo.Proxy{Name: full}
		}
	}
	a.mu.Lock()
	// The zero time: a core that comes up lists its own at once.
	a.proxies, a.provNodes, a.nodeProxies, a.nodeHome = maps.Clone(known), nodes, known, map[string]string{}
	a.groups, a.listed = nil, nodeLists{}
	a.nodesSig, a.nodesAt = sig, time.Time{}
	a.mu.Unlock()
}

func (a *App) onCoreStatus(s core.Status) {
	if a.revive != nil {
		a.revive.note(s)
	}
	a.mu.Lock()
	if a.monCancel != nil {
		a.monCancel()
		a.monCancel = nil
	}
	a.mu.Unlock()
	if s.State == core.Running {
		if c, err := a.core.Client(); err == nil {
			ctx, cancel := context.WithCancel(context.Background())
			a.mu.Lock()
			a.monCancel = cancel
			a.mu.Unlock()
			run := a.mon.Run
			if a.core.LogStreamed() {
				// The core manager streams this core's log already (Windows'
				// TUN core, which prints to no one) and feeds the monitor
				// with it: a second stream would have the core send every
				// entry twice (#200).
				run = a.mon.RunFed
			}
			go run(ctx, c)
		}
		go func() {
			a.applySystemProxy()
			a.applySystemDNS()
			a.refresh()
			a.locateExits(true)
		}()
	}
	a.emit()
}

// tunEntry is TUN as it really is. wanted is the user's choice and on is
// whether takeover is; installed is whether its core has its
// authorisation; fault is why that core did not start, when another runs
// in its place.
func tunEntry(wanted, on, installed bool, fault string, state core.State) Entry {
	e := Entry{Wanted: wanted, Status: "off"}
	switch {
	case !installed:
		e.Status = "install"
	case !on || !wanted:
	case fault != "":
		e.Status, e.Detail = "error", fmt.Sprintf(i18n.T("TUN 的内核没有启动，其余功能照常：%s", "The core TUN runs on didn't start; everything else works: %s"), fault)
	case state == core.Running:
		e.Status = "on"
	default:
		e.Status, e.Detail = "error", i18n.T("内核没有运行", "The core isn't running")
	}
	return e
}

