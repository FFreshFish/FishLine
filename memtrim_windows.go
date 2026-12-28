//go:build windows

package main

import "golang.org/x/sys/windows"

var (
	kernel32DLL                  = windows.NewLazySystemDLL("kernel32.dll")
	procEmptyWorkingSet          = kernel32DLL.NewProc("K32EmptyWorkingSet")
	procSetProcessWorkingSetSize = kernel32DLL.NewProc("SetProcessWorkingSetSize")
)

// trimWorkingSet asks Windows to release unused resident pages from the
// process working set when FishLine sits idle or hidden in the system tray,
// preferring K32EmptyWorkingSet with SetProcessWorkingSetSize fallback.
func trimWorkingSet() {
	proc := uintptr(windows.CurrentProcess())
	if procEmptyWorkingSet.Find() == nil {
		if r1, _, _ := procEmptyWorkingSet.Call(proc); r1 != 0 {
			return
		}
	}
	const trim = ^uintptr(0)
	_, _, _ = procSetProcessWorkingSetSize.Call(proc, trim, trim)
}
