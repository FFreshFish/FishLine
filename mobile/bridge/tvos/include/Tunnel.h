// Copyright (c) 2026 Willingforce LLC
// SPDX-License-Identifier: GPL-3.0-only

// Package tunnel's functions as gomobile declares them for iOS, over the C
// ones of main.go: the Swift of the packet tunnel calls either.

#import <Foundation/Foundation.h>
#include <stdint.h>
#include <stdlib.h>

NS_ASSUME_NONNULL_BEGIN

extern char *_Nullable fishlineTunnelStart(const char *dir, int32_t fd, int32_t memLimitMB);
extern void fishlineTunnelStop(void);
extern void fishlineTunnelNetworkChanged(void);
extern void fishlineTunnelWoke(void);
extern void fishlineTunnelFreeMemory(void);
extern char *fishlineTunnelGoStats(void);

/// The Go string s, which it frees.
static inline NSString *_TunnelTake(char *s) {
    NSString *str = [NSString stringWithUTF8String:s] ?: @"";
    free(s);
    return str;
}

static inline BOOL TunnelStart(NSString *_Nullable dir, int32_t fd, int32_t memLimitMB, NSError *_Nullable *_Nullable error) {
    char *why = fishlineTunnelStart((dir ?: @"").UTF8String, fd, memLimitMB);
    if (why == NULL) return YES;
    NSString *s = _TunnelTake(why);
    if (error != NULL) *error = [NSError errorWithDomain:@"go" code:1 userInfo:@{NSLocalizedDescriptionKey: s}];
    return NO;
}

static inline void TunnelStop(void) { fishlineTunnelStop(); }
static inline void TunnelNetworkChanged(void) { fishlineTunnelNetworkChanged(); }
static inline void TunnelWoke(void) { fishlineTunnelWoke(); }
static inline void TunnelFreeMemory(void) { fishlineTunnelFreeMemory(); }
static inline NSString *TunnelGoStats(void) { return _TunnelTake(fishlineTunnelGoStats()); }

NS_ASSUME_NONNULL_END
