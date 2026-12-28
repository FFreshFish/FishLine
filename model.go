package main

// Type aliases re-exporting FishLine's pure view-model contracts from
// internal/model so package main UI and app code share the exact same types
// with zero duplication. New packages should import internal/model directly.

import "github.com/FFreshFish/FishLine/internal/model"

type State = model.State

const (
	StateOK       = model.StateOK
	StateDegraded = model.StateDegraded
	StateError    = model.StateError
	StateOff      = model.StateOff
)

type (
	RuleSetView      = model.RuleSetView
	Snapshot         = model.Snapshot
	UpdateInfo       = model.UpdateInfo
	JustUpdated      = model.JustUpdated
	UpdateView       = model.UpdateView
	Issue            = model.Issue
	Core             = model.Core
	Entry            = model.Entry
	Takeover         = model.Takeover
	GatewayView      = model.GatewayView
	AutoView         = model.AutoView
	DeviceView       = model.DeviceView
	DeviceEvent      = model.DeviceEvent
	RouteView        = model.RouteView
	DownloadPickView = model.DownloadPickView
	Place            = model.Place
	Located          = model.Located
	NodeView         = model.NodeView
	NodeTest         = model.NodeTest
	DownloadTest     = model.DownloadTest
	SiteDelay        = model.SiteDelay
	Exit             = model.Exit
	Usage            = model.Usage
	ProviderView     = model.ProviderView
	ChainView        = model.ChainView
	ProviderRouting  = model.ProviderRouting
	ImportedView     = model.ImportedView
	GroupView        = model.GroupView
	MemberView       = model.MemberView
	Tick             = model.Tick
	RouteTick        = model.RouteTick
	AppRate          = model.AppRate
	Event            = model.Event
	Conn             = model.Conn
	LogLine          = model.LogLine

	ClashLinksView = model.ClashLinksView
	DevNet         = model.DevNet
	Note           = model.Note
	PackView       = model.PackView
	PackWaiting    = model.PackWaiting
	ProcessingView = model.ProcessingView
	CertView       = model.CertView
	WareView       = model.WareView
	Spent          = model.Spent
	HostSpent      = model.HostSpent
)
