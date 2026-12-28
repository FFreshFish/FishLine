//go:build !linux

package main

// reapOrphans has nothing to do: fishline runs in Linux containers only.
func reapOrphans(<-chan struct{}) {}
