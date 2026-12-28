package model

import (
	"encoding/json"
	"testing"

	"github.com/FFreshFish/FishLine/internal/routes"
)

func TestSnapshotConfigHelpers(t *testing.T) {
	var empty Snapshot
	if empty.Config() != nil {
		t.Fatal("empty snapshot Config() should be nil")
	}
	if empty.ByConfig(routes.Default) {
		t.Fatal("empty snapshot ByConfig should be false")
	}

	below := &ImportedView{Provider: "p1", Name: "sub"}
	s := Snapshot{Below: below}
	if s.Config() != below {
		t.Fatal("Config() should return Below when Imported is nil")
	}
	if !s.ByConfig(routes.Default) || s.ByConfig("ai") {
		t.Fatal("ByConfig() mismatch for Below mode")
	}

	imp := &ImportedView{Provider: "p2", Name: "full"}
	s.Imported = imp
	if s.Config() != imp {
		t.Fatal("Config() should prefer Imported over Below")
	}
	if !s.ByConfig("ai") {
		t.Fatal("ByConfig() should be true for any route under Imported")
	}
}

func TestNodeViewOnAndJSONRoundTrip(t *testing.T) {
	n := NodeView{
		Name:   "hk-1",
		Delay:  100,
		Tested: true,
		Routes: map[string]NodeTest{
			"ai": {Delay: 42, Tested: true, History: []int{42, 48}},
		},
	}
	onAI := n.On("ai")
	if onAI.Delay != 42 || !onAI.Tested {
		t.Fatalf("NodeView.On(ai) = %+v", onAI)
	}
	raw, err := json.Marshal(Snapshot{State: StateOK, Version: "0.1.0", Nodes: []NodeView{n}})
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	var got Snapshot
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	if got.State != StateOK || got.Version != "0.1.0" || len(got.Nodes) != 1 || got.Nodes[0].Name != "hk-1" {
		t.Fatalf("unexpected round-trip snapshot: %+v", got)
	}
}
