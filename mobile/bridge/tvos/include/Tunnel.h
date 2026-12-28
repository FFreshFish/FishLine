// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only

// Package tunnel's functions as gomobile declares them for iOS, over the C
// ones of main.go: the Swift of the packet tunnel calls either.

#import <Foundation/Foundation.h>
#include <stdint.h>
#include <stdlib.h>

NS_ASSUME_NONNULL_BEGIN

extern char *_Nullable fishTunnelStart(const char *dir, int32_t fd, int32_t memLimitMB);
extern void fishTunnelStop(void);
extern void fishTunnelNetworkChanged(void);
extern void fishTunnelWoke(void);
extern void fishTunnelFreeMemory(void);
extern char *fishTunnelGoStats(void);

/// The Go string s, which it frees.
static inline NSString *_TunnelTake(char *s) {
    NSString *str = [NSString stringWithUTF8String:s] ?: @"";
    free(s);
    return str;
}

static inline BOOL TunnelStart(NSString *_Nullable dir, int32_t fd, int32_t memLimitMB, NSError *_Nullable *_Nullable error) {
    char *why = fishTunnelStart((dir ?: @"").UTF8String, fd, memLimitMB);
    if (why == NULL) return YES;
    NSString *s = _TunnelTake(why);
    if (error != NULL) *error = [NSError errorWithDomain:@"go" code:1 userInfo:@{NSLocalizedDescriptionKey: s}];
    return NO;
}

static inline void TunnelStop(void) { fishTunnelStop(); }
static inline void TunnelNetworkChanged(void) { fishTunnelNetworkChanged(); }
static inline void TunnelWoke(void) { fishTunnelWoke(); }
static inline void TunnelFreeMemory(void) { fishTunnelFreeMemory(); }
static inline NSString *TunnelGoStats(void) { return _TunnelTake(fishTunnelGoStats()); }

NS_ASSUME_NONNULL_END
