//go:build !windows

package tun

// PreferredMetric is used on Windows to prioritize FishLine's Wintun adapter.
const PreferredMetric = 1

// BoostAdapterMetric is a no-op outside Windows.
func BoostAdapterMetric(string) error { return nil }
