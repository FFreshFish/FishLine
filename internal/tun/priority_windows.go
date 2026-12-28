//go:build windows

package tun

import (
	"os"
	"time"

	"github.com/FFreshFish/FishLine/internal/netif"
)

// PreferredMetric is the lowest Windows IP interface metric assigned to
// FishLine's Wintun adapter so its default routes win priority over coexisting
// proxy adapters (e.g. v2rayN / Bettbox) while still allowing them to coexist.
const PreferredMetric = 1

// BoostAdapterMetric pins the named Windows TUN adapter to PreferredMetric.
func BoostAdapterMetric(device string) error {
	idx, ok := netif.FindAdapterIndex(device)
	if !ok {
		return os.ErrNotExist
	}
	return netif.SetInterfaceMetric(idx, PreferredMetric)
}

// startMetricBooster runs inside the elevated TUN launcher to boost FishLine's
// Wintun adapter metric as soon as Mihomo creates it and keep it pinned across
// hot config reloads without holding significant memory.
func startMetricBooster(args []string) func() {
	cfgPath := configArg(args)
	quit := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		boost := func() bool {
			dev := coreDevice(cfgPath)
			return dev != "" && BoostAdapterMetric(dev) == nil
		}
		// Poll briskly right after core start until Wintun appears (~12s max).
		boosted := boost()
		if !boosted {
			fast := time.NewTicker(400 * time.Millisecond)
			for i := 0; i < 30 && !boosted; i++ {
				select {
				case <-quit:
					fast.Stop()
					return
				case <-fast.C:
					boosted = boost()
				}
			}
			fast.Stop()
		}
		// Keep priority pinned if Mihomo recreates Wintun on reload.
		slow := time.NewTicker(5 * time.Second)
		defer slow.Stop()
		for {
			select {
			case <-quit:
				return
			case <-slow.C:
				_ = boost()
			}
		}
	}()
	return func() {
		close(quit)
		<-done
	}
}
