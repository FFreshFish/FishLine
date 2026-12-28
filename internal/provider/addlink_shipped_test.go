package provider

import (
	"net/url"
	"testing"

	"github.com/FFreshFish/FishLine/internal/pack"
	"github.com/FFreshFish/FishLine/internal/routes"
)

// What the gallery's page opens for a group or service FishLine ships keeps
// the part after the #, which says which it is.
func TestAddLinkShipped(t *testing.T) {
	g := &pack.Catalog{}
	for _, st := range routes.Shipped() {
		l, err := ParseAddLink("fishline://add-pack?url=" + url.QueryEscape(g.ShippedLink(st.ID)))
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := g.Shipped(l.URL); !ok || got.ID != st.ID {
			t.Errorf("%s came back as %+v from %s", st.ID, got, l.URL)
		}
	}
}
