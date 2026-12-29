package block

import (
	"reflect"
	"testing"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
)

// TestItem_BlockChangerFor finds the item that turns the block standing in a
// spot into the wanted one.
func TestItem_BlockChangerFor(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	pos := cube.Pos{0, 64, 0}
	open := newPlacementTestSource(world.Overworld, nil)
	covered := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{pos.Side(cube.FaceUp): Stone{}})
	log := Log{Wood: OakWood(), Axis: cube.X}
	for _, test := range []struct {
		name         string
		src          world.BlockSource
		from, wanted world.Block
		want         item.BlockChanger
	}{
		{name: "strip a log", from: log, wanted: Log{Wood: OakWood(), Axis: cube.X, Stripped: true}, want: item.Axe{}},
		{name: "strip a log lying another way", from: log, wanted: Log{Wood: OakWood(), Axis: cube.Z, Stripped: true}},
		{name: "strip another wood", from: log, wanted: Log{Wood: BirchWood(), Axis: cube.X, Stripped: true}},
		{name: "put the bark back", from: Log{Wood: OakWood(), Axis: cube.X, Stripped: true}, wanted: log},
		{name: "wax copper", from: Copper{}, wanted: Copper{Waxed: true}, want: item.Honeycomb{}},
		{name: "scrape the wax off", from: Copper{Waxed: true}, wanted: Copper{}, want: item.Axe{}},
		{name: "scrape waxed oxidised copper clean", from: Copper{Waxed: true, Oxidation: OxidisedOxidation()}, wanted: Copper{}, want: item.Axe{}},
		{name: "age copper", from: Copper{}, wanted: Copper{Oxidation: OxidisedOxidation()}},
		{name: "dig a path", from: Grass{}, wanted: DirtPath{}, want: item.Shovel{}},
		{name: "dig a path under a block", src: covered, from: Grass{}, wanted: DirtPath{}},
		{name: "till dirt", from: Dirt{}, wanted: Farmland{Hydration: 7}, want: item.Hoe{}},
		{name: "till dirt under a block", src: covered, from: Dirt{}, wanted: Farmland{}},
		{name: "carve a pumpkin", from: Pumpkin{}, wanted: Pumpkin{Carved: true, Facing: cube.West}, want: item.Shears{}},
		{name: "wax a sign that already matches", from: Sign{Wood: OakWood(), Attach: StandingAttachment(0)}, wanted: Sign{Wood: OakWood(), Attach: StandingAttachment(0)}},
		{name: "the right block", from: Stone{}, wanted: Stone{}},
		{name: "another block", from: Stone{}, wanted: Dirt{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			src := test.src
			if src == nil {
				src = open
			}
			if got, ok := item.BlockChangerFor(world.DefaultBlockRegistry, src, pos, test.from, test.wanted); got != test.want || ok != (test.want != nil) {
				t.Fatalf("BlockChangerFor(%#v, %#v) = %#v, %v; want %#v", test.from, test.wanted, got, ok, test.want)
			}
		})
	}
}

// TestItem_BlockChangersListsEveryKind fails when a registered item changes
// blocks but BlockChangers does not list its kind.
func TestItem_BlockChangersListsEveryKind(t *testing.T) {
	listed := map[reflect.Type]bool{}
	for _, changer := range item.BlockChangers() {
		listed[reflect.TypeOf(changer)] = true
	}
	for _, it := range world.Items() {
		if _, ok := it.(item.BlockChanger); ok && !listed[reflect.TypeOf(it)] {
			t.Errorf("%T changes blocks but is not in BlockChangers", it)
		}
	}
}
