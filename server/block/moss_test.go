package block

import (
	"testing"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
)

func TestMoss_Palette(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	for name, want := range map[string]int{"minecraft:moss_block": 1, "minecraft:pale_moss_block": 1, "minecraft:pale_moss_carpet": 162} {
		t.Run(name, func(t *testing.T) {
			count := 0
			for _, b := range world.Blocks() {
				id, props := b.EncodeBlock()
				if id != name {
					continue
				}
				count++
				material, ok := b.(world.Item)
				if !ok {
					t.Fatalf("%s resolves to %T without an item", name, b)
				}
				if id, meta := material.EncodeItem(); id != name || meta != 0 {
					t.Fatalf("item = %s:%d", id, meta)
				}
				stack, ok := world.ItemByName(name, 0)
				if !ok {
					t.Fatal("missing inventory item")
				}
				info := b.(Breakable).BreakInfo()
				if info.Hardness != 0.1 || info.BlastResistance != 0.1 || !info.Harvestable(item.ToolNone{}) || !info.Effective(item.Hoe{Tier: item.ToolTierIron}) {
					t.Fatalf("wrong mining properties for %v", props)
				}
				drops := info.Drops(item.ToolNone{}, nil)
				_, n := world.PlacementItem(b)
				if props["upper_block_bit"] == uint8(1) {
					if n != 0 || len(drops) != 0 {
						t.Fatal("upper growth counted or dropped a second carpet")
					}
				} else if n != 1 || len(drops) != 1 || drops[0].Count() != 1 || drops[0].Item() != stack {
					t.Fatalf("want one default item for %v", props)
				}
			}
			if count != want {
				t.Fatalf("found %d states, want %d", count, want)
			}
		})
	}
}

func TestPaleMossCarpet_Placement(t *testing.T) {
	pos := cube.Pos{0, 64, 0}
	east, below, above := pos.Side(cube.FaceEast), pos.Side(cube.FaceDown), pos.Side(cube.FaceUp)
	src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{east: Stone{}, east.Side(cube.FaceUp): Stone{}})
	predict := func() []PredictedBlockChange {
		return predictPlacement(t, src, nil, east, cube.FaceWest, mgl64.Vec3{}, PaleMossCarpet{})
	}
	assertPlacementChanges(t, predict())
	src.blocks[below] = Stone{}
	base := PaleMossCarpet{East: ShortWallConnection()}
	assertPlacementChanges(t, predict(), PredictedBlockChange{Pos: pos, Block: base})
	src.blocks[pos] = base
	view := newPlacementViewForTest(src)
	if !world.RunBlockTransaction(view, func(tx *world.Tx) {
		if base.BoneMeal(pos, tx) == item.BoneMealResultNone {
			t.Fatal("did not grow up the wall")
		}
		base.NeighbourUpdateTick(pos, above, tx)
		if got := tx.Block(above); got != (PaleMossCarpet{UpperPart: true, East: ShortWallConnection()}) {
			t.Fatalf("upper = %+v", got)
		}
		tall := PaleMossCarpet{East: TallWallConnection()}
		if got := tx.Block(pos); got != tall {
			t.Fatalf("base = %+v", got)
		}
		tx.SetBlock(above, Air{}, nil)
		tall.NeighbourUpdateTick(pos, above, tx)
		if got := tx.Block(pos); got != base {
			t.Fatalf("base after removing growth = %+v", got)
		}
	}) {
		t.Fatal("incomplete block transaction")
	}
}
