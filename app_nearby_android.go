//go:build android

package main

import (
	"github.com/FFreshFish/FishLine/internal/droidnsd"
	"github.com/FFreshFish/FishLine/internal/nearby"
)

// nearbyHostKind is what this Android device is to the others nearby: a TV
// or a phone.
func nearbyHostKind() string {
	if tvMode() {
		return nearby.KindTV
	}
	return nearby.KindAndroid
}

// hostDeviceName is the name the device goes by, set in its settings, else
// its model: Go's hostname there is "localhost".
func hostDeviceName() string {
	n, err := droidnsd.NewNsd()
	if err != nil {
		return ""
	}
	return n.DeviceName()
}
