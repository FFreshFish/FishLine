// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only

//go:build tvos

// Command tvos is package tunnel as a C library for the Apple TV's packet
// tunnel, where iOS's has it from gomobile, which binds nothing for tvOS.
// include/Tunnel.h makes of it the functions gomobile would, so that the
// extension's Swift is the same for both (mobile/ios/build-tunnel.sh).
package main

// #include <stdint.h>
import "C"

import "github.com/FFreshFish/FishLine/mobile/bridge/tunnel"

// fishlineTunnelStart is tunnel.Start: why it failed, for the caller to free,
// or NULL.
//
//export fishlineTunnelStart
func fishlineTunnelStart(dir *C.char, fd, memLimitMB C.int32_t) *C.char {
	if err := tunnel.Start(C.GoString(dir), int32(fd), int32(memLimitMB)); err != nil {
		return C.CString(err.Error())
	}
	return nil
}

//export fishlineTunnelStop
func fishlineTunnelStop() { tunnel.Stop() }

//export fishlineTunnelNetworkChanged
func fishlineTunnelNetworkChanged() { tunnel.NetworkChanged() }

//export fishlineTunnelWoke
func fishlineTunnelWoke() { tunnel.Woke() }

//export fishlineTunnelFreeMemory
func fishlineTunnelFreeMemory() { tunnel.FreeMemory() }

// fishlineTunnelGoStats is tunnel.GoStats, for the caller to free.
//
//export fishlineTunnelGoStats
func fishlineTunnelGoStats() *C.char { return C.CString(tunnel.GoStats()) }

func main() {}
