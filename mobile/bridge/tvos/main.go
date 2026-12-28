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

import "github.com/fish/fish/mobile/bridge/tunnel"

// fishTunnelStart is tunnel.Start: why it failed, for the caller to free,
// or NULL.
//
//export fishTunnelStart
func fishTunnelStart(dir *C.char, fd, memLimitMB C.int32_t) *C.char {
	if err := tunnel.Start(C.GoString(dir), int32(fd), int32(memLimitMB)); err != nil {
		return C.CString(err.Error())
	}
	return nil
}

//export fishTunnelStop
func fishTunnelStop() { tunnel.Stop() }

//export fishTunnelNetworkChanged
func fishTunnelNetworkChanged() { tunnel.NetworkChanged() }

//export fishTunnelWoke
func fishTunnelWoke() { tunnel.Woke() }

//export fishTunnelFreeMemory
func fishTunnelFreeMemory() { tunnel.FreeMemory() }

// fishTunnelGoStats is tunnel.GoStats, for the caller to free.
//
//export fishTunnelGoStats
func fishTunnelGoStats() *C.char { return C.CString(tunnel.GoStats()) }

func main() {}
