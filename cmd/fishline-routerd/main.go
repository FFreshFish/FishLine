package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/FFreshFish/FishLine/internal/brand"
	"github.com/FFreshFish/FishLine/internal/routerd"
)

func main() {
	// FishLine low-memory residency profile for OpenWrt/iStoreOS side routers.
	debug.SetMemoryLimit(48 << 20)
	debug.SetGCPercent(30)

	cfg := routerd.DefaultConfig()
	flag.StringVar(&cfg.Listen, "listen", cfg.Listen, "HTTP listen address")
	flag.StringVar(&cfg.Mode, "mode", cfg.Mode, "Runtime mode: coexist or standalone")
	flag.StringVar(&cfg.MihomoAPI, "mihomo-api", cfg.MihomoAPI, "Mihomo External Controller URL")
	flag.StringVar(&cfg.MihomoSecret, "mihomo-secret", cfg.MihomoSecret, "Mihomo External Controller secret")
	flag.IntVar(&cfg.ProxyPort, "proxy-port", cfg.ProxyPort, "Local Mihomo HTTP/mixed proxy port")
	flag.StringVar(&cfg.DataDir, "data-dir", cfg.DataDir, "FishLine router persistent data directory")
	flag.StringVar(&cfg.OpenClashDir, "openclash-dir", cfg.OpenClashDir, "OpenClash config directory")
	flag.StringVar(&cfg.ProfilesDir, "profiles-dir", cfg.ProfilesDir, "FishLine profiles directory")
	flag.Parse()

	srv := routerd.NewServer(cfg)
	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()
	srv.StartBackground(bgCtx)

	httpSrv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("%s Router Daemon v%s listening on %s (mode=%s mihomo=%s proxy=:%d)",
			brand.Name, brand.Version, cfg.Listen, cfg.Mode, cfg.MihomoAPI, cfg.ProxyPort)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen error: %v", err)
		}
	}()

	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
}
