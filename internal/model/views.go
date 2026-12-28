package model

// Secondary view-model structs embedded by Snapshot, Tick, and UI surfaces.
// Extracted from package main so UI, app orchestration, and future headless
// packages share pure data contracts with zero UI/runtime dependencies.

import (
	"time"

	"github.com/FFreshFish/FishLine/internal/devnet"
)

// ClashLinksView is the option as the settings show it.
type ClashLinksView struct {
	// Can is false in a build that registers nothing.
	Can bool `json:"can"`
	// Asked: the user turned it on.
	Asked bool `json:"asked"`
	// Ours: the system opens clash:// with FishLine. Without Asked too, on a
	// Mac where no other app does.
	Ours bool `json:"ours"`
	// By names the other app that opens it, "" for none or unknown.
	By string `json:"by,omitempty"`
}

// On reports whether clash:// links are both requested and handled by FishLine.
func (v ClashLinksView) On() bool { return v.Asked && v.Ours }

// DevNet is what 开发者网络 shows of this machine.
type DevNet struct {
	Env devnet.Env `json:"env"`
	// Warnings are for the user's eyes, in the interface's language.
	Warnings []string `json:"warnings,omitempty"`
	// Exports is a line for a shell, that points it at the proxy.
	Exports string `json:"exports"`
	// Unsets is the line that takes it off again.
	Unsets string `json:"unsets"`
}

// Note is one line of 最近事件. It holds what happened, not the words, which
// follow the interface's language (noteWords).
type Note struct {
	Time    time.Time `json:"time"`
	Kind    string    `json:"kind"`
	Route   string    `json:"route,omitempty"`
	Name    string    `json:"name,omitempty"`
	From    string    `json:"from,omitempty"`
	On      bool      `json:"on,omitempty"`
	Bad     bool      `json:"bad,omitempty"`
	Added   int       `json:"added,omitempty"`
	Removed int       `json:"removed,omitempty"`
}

// PackView is what is known of an installed pack, for its service's page,
// or its group's.
type PackView struct {
	// Name is a group pack's, its group's; "" for a service pack.
	Name      string    `json:"name,omitempty"`
	Source    string    `json:"source"`
	UpdatedAt time.Time `json:"updatedAt"`
	Error     string    `json:"error,omitempty"`
	// Pending are the apps, on every platform, an update added that the
	// user hasn't agreed to; the service's Pending are this platform's.
	Pending []string `json:"pending,omitempty"`
	// Waiting are the services an update added to a group pack, not in use
	// until the user agrees (agreePackServices).
	Waiting []PackWaiting `json:"waiting,omitempty"`
}

// PackWaiting is a service of a group pack waiting for the user's yes.
type PackWaiting struct {
	ID    string   `json:"id"` // in the pack
	Name  string   `json:"name"`
	Sites int      `json:"sites"`
	Sets  int      `json:"sets,omitempty"`
	Apps  []string `json:"apps,omitempty"` // on this platform
}

// ProcessingView is 请求处理 as it is now. The sites and the rules are the
// settings'.
type ProcessingView struct {
	Here   bool     `json:"here"` // this system has it
	State  string   `json:"state"`
	Detail string   `json:"detail,omitempty"`
	Cert   CertView `json:"cert"`
}

// CertView is the certificate HTTPS is read with.
type CertView struct {
	Made        bool      `json:"made"`
	Trusted     bool      `json:"trusted"` // by the system
	Name        string    `json:"name,omitempty"`
	Fingerprint string    `json:"fingerprint,omitempty"` // SHA-256
	Until       time.Time `json:"until,omitzero"`
}

// WareView is one of the things sold, as it is sold here.
type WareView struct {
	Sold  bool   `json:"sold"` // it is bought here, rather than free
	Owned bool   `json:"owned"`
	Price string `json:"price,omitempty"`
	Note  string `json:"note,omitempty"`
	Busy  string `json:"busy,omitempty"` // "buy", "restore" or "price"
}

// Spent is what a range of time carried, by route and by host, for the
// expanded 分析: the monitor's ledger (internal/monitor/ledger.go) with its
// groups turned into routes.
type Spent struct {
	Range time.Duration `json:"range"`
	// Since is where the counting starts: Range before now, or when the
	// app started if that is later (the ledger lives in memory).
	Since   time.Time        `json:"since"`
	ByRoute map[string]int64 `json:"byRoute"` // bytes downloaded
	// Unsorted is the bytes downloaded whose group and host nobody knows:
	// the connection was over before the monitor could see it.
	Unsorted int64       `json:"unsorted,omitempty"`
	Blocked  int         `json:"blocked"` // dials a rule refused
	Failed   int         `json:"failed"`
	Hosts    []HostSpent `json:"hosts"` // busiest first
}

type HostSpent struct {
	Host  string `json:"host"`
	App   string `json:"app"`
	Route string `json:"route"` // "" when no route claims its group
	Bytes int64  `json:"bytes"`
}
