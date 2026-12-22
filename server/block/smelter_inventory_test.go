package block

import (
	"testing"

	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

func TestSmelter_ContainerSlotSourceID(t *testing.T) {
	for _, test := range []struct {
		name    string
		smelter Smelter
		input   byte
	}{
		{"furnace", Furnace{}, protocol.ContainerFurnaceIngredient},
		{"lit furnace", Furnace{Lit: true}, protocol.ContainerFurnaceIngredient},
		{"blast furnace", BlastFurnace{}, protocol.ContainerBlastFurnaceIngredient},
		{"smoker", Smoker{}, protocol.ContainerSmokerIngredient},
	} {
		t.Run(test.name, func(t *testing.T) {
			want := []byte{test.input, protocol.ContainerFurnaceFuel, protocol.ContainerFurnaceResult}
			for slot := range test.smelter.ContainerSize() {
				if id, ok := test.smelter.ContainerSlotSourceID(slot); !ok || id != want[slot] {
					t.Errorf("ContainerSlotSourceID(%d) = %d, %t, want %d", slot, id, ok, want[slot])
				}
			}
			for _, slot := range []int{-1, 3} {
				if id, ok := test.smelter.ContainerSlotSourceID(slot); ok {
					t.Errorf("ContainerSlotSourceID(%d) = %d, want none", slot, id)
				}
			}
		})
	}
}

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
