//go:build !linux

package main

// reapOrphans has nothing to do: fish runs in Linux containers only.
func reapOrphans(<-chan struct{}) {}
