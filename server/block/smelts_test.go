package block

import (
	"testing"

	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
)

func TestSmelter_Smelts(t *testing.T) {
	for _, test := range []struct {
		name                          string
		item                          world.Item
		furnace, blastFurnace, smoker bool
	}{
		{"ore", item.RawIron{}, true, true, false},
		{"food", item.Beef{}, true, false, true},
		{"cooked food", item.Beef{Cooked: true}, false, false, false},
		{"other", Cobblestone{}, true, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			info := test.item.(item.Smeltable).SmeltInfo()
			for _, s := range []struct {
				smelter Smelter
				want    bool
			}{{Furnace{}, test.furnace}, {BlastFurnace{}, test.blastFurnace}, {Smoker{}, test.smoker}} {
				if got := s.smelter.Smelts(info); got != s.want {
					t.Errorf("%T.Smelts() = %t, want %t", s.smelter, got, s.want)
				}
			}
		})
	}
}
