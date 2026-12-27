package block

import (
	"testing"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/df-mc/dragonfly/server/world/chunk"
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
	t.Run("user_without_placer", testPaleMossCarpetFallback)
	t.Run("legacy_chunk", testPaleMossCarpetLegacyChunk)
}

func testPaleMossCarpetFallback(t *testing.T) {
	w := (world.Config{Synchronous: true, RandSource: paleMossGrowthRandom{}}).New()
	t.Cleanup(func() { _ = w.Close() })
	pos := cube.Pos{8, 64, 8}
	below, east, above := pos.Side(cube.FaceDown), pos.Side(cube.FaceEast), pos.Side(cube.FaceUp)
	user := struct{ item.User }{}
	if err := w.Do(func(tx *world.Tx) {
		tx.SetBlock(below, Stone{}, nil)
		tx.SetBlock(east, Stone{}, nil)
		tx.SetBlock(east.Side(cube.FaceUp), Stone{}, nil)
		ctx := &item.UseContext{}
		used := (PaleMossCarpet{}).UseOnBlock(below, cube.FaceUp, mgl64.Vec3{}, tx, user, ctx)
		if got := tx.Block(pos); got != (PaleMossCarpet{East: ShortWallConnection()}) {
			t.Fatalf("placed base = %+v, want short east side", got)
		}
		if !used || ctx.CountSub != 1 {
			t.Fatalf("UseOnBlock = %t, CountSub = %d, want true and 1", used, ctx.CountSub)
		}
		if got := tx.Block(above); got != (Air{}) {
			t.Fatalf("upper before scheduled tick = %+v, want air", got)
		}
	}).Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
	w.AdvanceTick()
	if err := w.Do(func(tx *world.Tx) {
		if got := tx.Block(above); got != (PaleMossCarpet{UpperPart: true, East: ShortWallConnection()}) {
			t.Fatalf("upper after scheduled tick = %+v, want short east upper side", got)
		}
		if got := tx.Block(pos); got != (PaleMossCarpet{East: TallWallConnection()}) {
			t.Fatalf("base after scheduled tick = %+v, want tall east side", got)
		}
	}).Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
}

type paleMossGrowthRandom struct{}

func (paleMossGrowthRandom) Uint64() uint64 { return ^uint64(0) }

func testPaleMossCarpetLegacyChunk(t *testing.T) {
	br := world.DefaultBlockRegistry
	br.Finalize()
	c := chunk.New(br, world.Overworld.Range())
	c.MarkLegacyStates()
	dry, wet, supported := cube.Pos{3, 79, 8}, cube.Pos{7, 79, 8}, cube.Pos{11, 79, 8}
	wants := map[cube.Pos]world.Block{}
	water := Water{Depth: 8, Still: true}
	for _, pos := range []cube.Pos{dry, wet, supported} {
		above, east := pos.Side(cube.FaceUp), pos.Side(cube.FaceEast)
		set := func(at cube.Pos, b world.Block) {
			c.SetBlock(uint8(at[0]), int16(at[1]), uint8(at[2]), 0, br.BlockRuntimeID(b))
		}
		set(pos.Side(cube.FaceDown), Stone{})
		set(east, Stone{})
		set(pos, PaleMossCarpet{East: TallWallConnection()})
		set(above, PaleMossCarpet{UpperPart: true, East: TallWallConnection()})
		wants[pos], wants[above] = PaleMossCarpet{East: ShortWallConnection()}, Air{}
		if pos == wet {
			c.SetBlock(uint8(above[0]), int16(above[1]), uint8(above[2]), 1, br.BlockRuntimeID(water))
			wants[above] = water
		}
		if pos == supported {
			west := pos.Side(cube.FaceWest)
			set(west, Stone{})
			set(west.Side(cube.FaceUp), Stone{})
			set(above, PaleMossCarpet{UpperPart: true, East: ShortWallConnection(), West: TallWallConnection()})
			wants[pos] = PaleMossCarpet{East: ShortWallConnection(), West: TallWallConnection()}
			wants[above] = PaleMossCarpet{UpperPart: true, West: TallWallConnection()}
		}
	}
	w := (world.Config{Synchronous: true, Provider: paleMossLegacyProvider{c: c}}).New()
	t.Cleanup(func() { _ = w.Close() })
	if err := w.Do(func(tx *world.Tx) {
		for x := -1; x <= 1; x++ {
			for z := -1; z <= 1; z++ {
				tx.Block(cube.Pos{x * 16, dry[1], z * 16})
			}
		}
		if c.LegacyStates() {
			t.Fatal("legacy chunk did not upgrade")
		}
		for pos, want := range wants {
			if got := tx.Block(pos); got != want {
				t.Errorf("block at %v after upgrade = %#v, want %#v", pos, got, want)
			}
		}
	}).Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
}

type paleMossLegacyProvider struct {
	world.NopProvider
	c *chunk.Chunk
}

func (p paleMossLegacyProvider) LoadColumn(pos world.ChunkPos, _ world.Dimension) (*chunk.Column, error) {
	if pos == (world.ChunkPos{}) {
		return &chunk.Column{Chunk: p.c}, nil
	}
	return nil, world.ErrColumnNotFound
}
