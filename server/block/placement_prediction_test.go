package block

import (
	"context"
	"slices"
	"testing"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
)

func TestBlock_PredictedBlockAt(t *testing.T) {
	t.Parallel()

	var (
		pos          = cube.Pos{4, 64, 7}
		other        = pos.Side(cube.FaceEast)
		water        = Water{Still: true, Depth: 8}
		flowingWater = Water{Depth: 4}
	)
	interleaved := []PredictedBlockChange{
		{Pos: pos, Block: Stone{}},
		{Pos: other, Block: water, Layer: 1},
		{Pos: pos, Block: water, Layer: 1},
		{Pos: pos, Block: Dirt{}},
		{Pos: pos, Block: flowingWater, Layer: 1},
		{Pos: other, Block: Obsidian{}},
		{Pos: pos, Block: Cobblestone{}},
		{Pos: other, Block: flowingWater, Layer: 1},
	}
	tests := []struct {
		name    string
		changes []PredictedBlockChange
		pos     cube.Pos
		layer   uint8
		want    world.Block
		wantOK  bool
	}{
		{
			name: "last primary write wins",
			changes: []PredictedBlockChange{
				{Pos: pos, Block: Stone{}},
				{Pos: pos, Block: Dirt{}},
				{Pos: pos, Block: Cobblestone{}},
			},
			pos: pos, want: Cobblestone{}, wantOK: true,
		},
		{
			name: "last secondary write wins",
			changes: []PredictedBlockChange{
				{Pos: pos, Block: water, Layer: 1},
				{Pos: pos, Block: flowingWater, Layer: 1},
			},
			pos: pos, layer: 1, want: flowingWater, wantOK: true,
		},
		{
			name:    "primary ignores interleaved positions and layers",
			changes: interleaved,
			pos:     pos, want: Cobblestone{}, wantOK: true,
		},
		{
			name:    "secondary ignores interleaved positions and layers",
			changes: interleaved,
			pos:     pos, layer: 1, want: flowingWater, wantOK: true,
		},
		{
			name: "explicit primary air clear",
			changes: []PredictedBlockChange{
				{Pos: pos, Block: Stone{}},
				{Pos: pos, Block: Air{}},
				{Pos: pos, Block: water, Layer: 1},
			},
			pos: pos, want: Air{}, wantOK: true,
		},
		{
			name: "explicit secondary air clear",
			changes: []PredictedBlockChange{
				{Pos: pos, Block: water, Layer: 1},
				{Pos: pos, Block: Air{}, Layer: 1},
				{Pos: pos, Block: Stone{}},
			},
			pos: pos, layer: 1, want: Air{}, wantOK: true,
		},
		{
			name: "matched nil block",
			changes: []PredictedBlockChange{
				{Pos: pos, Block: Stone{}},
				{Pos: pos, Block: nil},
			},
			pos: pos, wantOK: true,
		},
		{
			name:    "no matching position",
			changes: interleaved,
			pos:     pos.Side(cube.FaceWest),
		},
		{
			name:    "no matching layer",
			changes: interleaved,
			pos:     pos, layer: 2,
		},
		{
			name:    "secondary write does not match primary",
			changes: []PredictedBlockChange{{Pos: pos, Block: water, Layer: 1}},
			pos:     pos,
		},
		{
			name:    "primary write does not match secondary",
			changes: []PredictedBlockChange{{Pos: pos, Block: Stone{}}},
			pos:     pos, layer: 1,
		},
		{
			name:    "empty input",
			changes: []PredictedBlockChange{},
			pos:     pos,
		},
		{
			name: "nil input",
			pos:  pos,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			before := slices.Clone(test.changes)
			got, ok := PredictedBlockAt(test.changes, test.pos, test.layer)
			if got != test.want || ok != test.wantOK {
				t.Fatalf("PredictedBlockAt(%#v, %v, %d) = %#v, %v; want %#v, %v", test.changes, test.pos, test.layer, got, ok, test.want, test.wantOK)
			}
			if !slices.Equal(test.changes, before) {
				t.Fatalf("changes modified: got %#v, want %#v", test.changes, before)
			}
		})
	}
}

func TestBlock_PredictPlacementCanonicalBehaviour(t *testing.T) {
	clicked := cube.Pos{4, 64, 7}
	user := &PlacementPose{Position: clicked.Vec3Centre(), Rotation: cube.Rotation{90, 0}}

	t.Run("slab merge", func(t *testing.T) {
		slab := Slab{Block: Stone{}}
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{clicked: slab})
		changes := predictPlacement(t, src, user, clicked, cube.FaceUp, mgl64.Vec3{0.5, 1, 0.5}, slab)
		if len(changes) != 1 {
			t.Fatalf("changes = %v, want one", changes)
		}
		got, ok := changes[0].Block.(Slab)
		if !ok || !got.Double || changes[0].Pos != clicked {
			t.Fatalf("change = %#v, want a double slab at %v", changes[0], clicked)
		}
	})

	t.Run("dead bush substrate", func(t *testing.T) {
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{clicked: Stone{}})
		if changes := predictPlacement(t, src, user, clicked, cube.FaceUp, mgl64.Vec3{}, DeadBush{}); len(changes) != 0 {
			t.Fatalf("changes = %v, want no placement on stone", changes)
		}
		src.blocks[clicked] = Sand{}
		if changes := predictPlacement(t, src, user, clicked, cube.FaceUp, mgl64.Vec3{}, DeadBush{}); len(changes) != 1 {
			t.Fatalf("changes = %v, want placement on sand", changes)
		}
	})

	t.Run("layered liquid", func(t *testing.T) {
		placePos := clicked.Side(cube.FaceUp)
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{clicked: Sand{}})
		src.liquids[placePos] = Water{Still: true, Depth: 8}
		changes := predictPlacement(t, src, user, clicked, cube.FaceUp, mgl64.Vec3{}, Kelp{})
		if len(changes) != 1 {
			t.Fatalf("changes = %v, want one", changes)
		}
		kelp, ok := changes[0].Block.(Kelp)
		if !ok || kelp.Age < 0 || kelp.Age > 24 || changes[0].Pos != placePos {
			t.Fatalf("change = %#v, want kelp aged 0-24 at %v", changes[0], placePos)
		}
	})

	t.Run("wall connections", func(t *testing.T) {
		placePos := clicked.Side(cube.FaceUp)
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{
			clicked:                      Stone{},
			placePos.Side(cube.FaceEast): Stone{},
		})
		changes := predictPlacement(t, src, user, clicked, cube.FaceUp, mgl64.Vec3{}, Wall{Block: Cobblestone{}})
		if len(changes) != 1 {
			t.Fatalf("changes = %v, want one", changes)
		}
		wall, ok := changes[0].Block.(Wall)
		if !ok || wall.EastConnection == NoWallConnection() {
			t.Fatalf("change = %#v, want east-connected wall", changes[0])
		}
	})

	t.Run("chest pairing", func(t *testing.T) {
		placePos := clicked.Side(cube.FaceUp)
		pairPos := placePos.Side(cube.FaceNorth)
		pair := NewChest()
		pair.Facing = cube.East
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{
			clicked: Stone{},
			pairPos: pair,
		})
		changes := predictPlacement(t, src, user, clicked, cube.FaceUp, mgl64.Vec3{}, NewChest())
		if len(changes) != 2 {
			t.Fatalf("changes = %v, want paired chest writes", changes)
		}
		placed, placedOK := changes[0].Block.(Chest)
		paired, pairedOK := changes[1].Block.(Chest)
		if !placedOK || !pairedOK || !placed.paired || !paired.paired || changes[1].Pos != pairPos {
			t.Fatalf("changes = %#v, want both halves paired", changes)
		}
	})

	t.Run("standing skull rotation", func(t *testing.T) {
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{clicked: Stone{}})
		changes := predictPlacement(t, src, user, clicked, cube.FaceUp, mgl64.Vec3{}, Skull{Type: SkeletonSkull()})
		if len(changes) != 1 {
			t.Fatalf("changes = %v, want one", changes)
		}
		skull, ok := changes[0].Block.(Skull)
		if !ok || skull.Attach.Uint8() != StandingAttachment(user.Rotation.Orientation()).Uint8() {
			t.Fatalf("change = %#v, want standing orientation %v", changes[0], user.Rotation.Orientation())
		}
	})

	t.Run("plain block on solid face", func(t *testing.T) {
		placePos := clicked.Side(cube.FaceUp)
		for _, b := range []world.Block{Cobblestone{}, Dirt{}, Stone{}, Planks{}, Obsidian{}} {
			src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{clicked: Stone{}})
			changes := predictPlacement(t, src, user, clicked, cube.FaceUp, mgl64.Vec3{0.5, 1, 0.5}, b)
			if len(changes) != 1 {
				t.Fatalf("%T: changes = %v, want one", b, changes)
			}
			if changes[0].Pos != placePos || changes[0].Block != b {
				t.Fatalf("%T: change = %#v, want %#v at %v", b, changes[0], b, placePos)
			}
		}
	})

	t.Run("plain block replaces clicked block", func(t *testing.T) {
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{clicked: Air{}})
		changes := predictPlacement(t, src, user, clicked, cube.FaceUp, mgl64.Vec3{}, Cobblestone{})
		if len(changes) != 1 || changes[0].Pos != clicked {
			t.Fatalf("changes = %#v, want cobblestone written at the clicked air block %v", changes, clicked)
		}
	})

	t.Run("unknown block replaces clicked unknown block", func(t *testing.T) {
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{clicked: paletteBlock(t, "minecraft:leaf_litter")})
		changes := predictPlacement(t, src, user, clicked, cube.FaceUp, mgl64.Vec3{}, paletteBlock(t, "minecraft:cartography_table"))
		if len(changes) != 1 || changes[0].Pos != clicked {
			t.Fatalf("changes = %#v, want the leaf litter at %v replaced", changes, clicked)
		}
	})

	t.Run("plain block needs a replaceable target", func(t *testing.T) {
		placePos := clicked.Side(cube.FaceUp)
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{
			clicked:  Stone{},
			placePos: Stone{},
		})
		if changes := predictPlacement(t, src, user, clicked, cube.FaceUp, mgl64.Vec3{}, Cobblestone{}); len(changes) != 0 {
			t.Fatalf("changes = %v, want no placement into an occupied position", changes)
		}
	})

	t.Run("plain block outside world range", func(t *testing.T) {
		top := cube.Pos{clicked[0], world.Overworld.Range().Max(), clicked[2]}
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{top: Stone{}})
		if changes := predictPlacement(t, src, user, top, cube.FaceUp, mgl64.Vec3{}, Cobblestone{}); len(changes) != 0 {
			t.Fatalf("changes = %v, want no placement above the build limit", changes)
		}
	})

	t.Run("unknown placement target", func(t *testing.T) {
		placePos := clicked.Side(cube.FaceUp)
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{clicked: Stone{}})
		src.unknown[placePos] = true
		if changes, known := PredictPlacement(src, user, clicked, cube.FaceUp, mgl64.Vec3{}, Cobblestone{}); known {
			t.Fatalf("prediction was known with an unloaded target: changes=%v", changes)
		}
	})

	t.Run("wet sponge in nether", func(t *testing.T) {
		src := newPlacementTestSource(world.Nether, map[cube.Pos]world.Block{clicked: Stone{}})
		changes := predictPlacement(t, src, user, clicked, cube.FaceUp, mgl64.Vec3{}, Sponge{Wet: true})
		if len(changes) != 1 {
			t.Fatalf("changes = %v, want one", changes)
		}
		sponge, ok := changes[0].Block.(Sponge)
		if !ok || sponge.Wet {
			t.Fatalf("change = %#v, want dry sponge", changes[0])
		}
	})
}

func TestBlock_PlacementViewMirrorsLiquidDisplacement(t *testing.T) {
	pos := cube.Pos{4, 64, 7}
	sourceWater := Water{Still: true, Depth: 8}
	stoneSlab := Slab{Block: Stone{}}

	t.Run("primary liquid moves to layer one", func(t *testing.T) {
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{pos: sourceWater})
		view := newPlacementViewForTest(src)
		view.SetBlock(pos, stoneSlab, nil)

		if got := view.Block(pos); got != stoneSlab {
			t.Fatalf("primary block = %#v, want %#v", got, stoneSlab)
		}
		if got, ok := view.Liquid(pos); !ok || got != sourceWater {
			t.Fatalf("liquid = %#v, %v; want displaced source water", got, ok)
		}
		assertPlacementChanges(t, view.changes,
			PredictedBlockChange{Pos: pos, Block: sourceWater, Layer: 1},
			PredictedBlockChange{Pos: pos, Block: stoneSlab},
		)
	})

	t.Run("solid replacement clears layer one", func(t *testing.T) {
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{pos: stoneSlab})
		src.liquids[pos] = sourceWater
		view := newPlacementViewForTest(src)
		view.SetBlock(pos, Stone{}, nil)

		if got, ok := view.Liquid(pos); ok {
			t.Fatalf("liquid = %#v, %v; want cleared", got, ok)
		}
		assertPlacementChanges(t, view.changes,
			PredictedBlockChange{Pos: pos, Block: Air{}, Layer: 1},
			PredictedBlockChange{Pos: pos, Block: Stone{}},
		)
	})

	t.Run("merging a wet slab clears the water", func(t *testing.T) {
		doubleSlab := stoneSlab
		doubleSlab.Double = true
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{pos: stoneSlab})
		src.liquids[pos] = sourceWater
		view := newPlacementViewForTest(src)
		view.SetBlock(pos, doubleSlab, nil)
		if got, wet := view.Liquid(pos); wet {
			t.Errorf("predicted double slab retained water: %v", got)
		}

		w := world.Config{Synchronous: true}.New()
		defer w.Close()
		runWorld(w, func(tx *world.Tx) {
			tx.SetBlock(pos, stoneSlab, nil)
			tx.SetLiquid(pos, sourceWater)
			tx.SetBlock(pos, doubleSlab, nil)
			if got, wet := tx.Liquid(pos); wet {
				t.Errorf("double slab retained water: %v", got)
			}
		})
	})

	t.Run("later writes observe earlier layer changes", func(t *testing.T) {
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{pos: sourceWater})
		view := newPlacementViewForTest(src)
		view.SetBlock(pos, stoneSlab, nil)
		view.SetBlock(pos, Stone{}, nil)

		if got := view.Block(pos); got != (Stone{}) {
			t.Fatalf("primary block = %#v, want stone", got)
		}
		if got, ok := view.Liquid(pos); ok {
			t.Fatalf("liquid = %#v, %v; want cleared", got, ok)
		}
		assertPlacementChanges(t, view.changes,
			PredictedBlockChange{Pos: pos, Block: sourceWater, Layer: 1},
			PredictedBlockChange{Pos: pos, Block: stoneSlab},
			PredictedBlockChange{Pos: pos, Block: Air{}, Layer: 1},
			PredictedBlockChange{Pos: pos, Block: Stone{}},
		)
	})

	t.Run("removing displacer restores liquid to primary", func(t *testing.T) {
		src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{pos: stoneSlab})
		src.liquids[pos] = sourceWater
		view := newPlacementViewForTest(src)
		view.SetBlock(pos, Air{}, nil)

		if got := view.Block(pos); got != sourceWater {
			t.Fatalf("primary block = %#v, want restored source water", got)
		}
		assertPlacementChanges(t, view.changes,
			PredictedBlockChange{Pos: pos, Block: Air{}, Layer: 1},
			PredictedBlockChange{Pos: pos, Block: sourceWater},
		)
	})
}

func TestBlock_ReplacingWaterloggedBlockChecksSecondaryLiquid(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	lichen, ok := world.BlockByName("minecraft:glow_lichen", map[string]any{"multi_face_direction_bits": int32(1)})
	if !ok {
		t.Fatal("missing floor lichen")
	}
	pos := cube.Pos{0, 64, 0}
	for _, test := range []struct {
		name  string
		depth int
		keep  bool
	}{
		{name: "flowing water", depth: 7},
		{name: "source water", depth: 8, keep: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			rod := EndRod{}
			water := Water{Depth: test.depth}
			src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{pos: rod})
			src.liquids[pos] = water
			view := newPlacementViewForTest(src)
			view.SetBlock(pos, lichen, nil)
			if got, wet := view.Liquid(pos); wet != test.keep || wet && got != water {
				t.Errorf("predicted liquid = %v, %v; want keep = %v", got, wet, test.keep)
			}

			w := world.Config{Synchronous: true}.New()
			defer w.Close()
			runWorld(w, func(tx *world.Tx) {
				tx.SetBlock(pos, rod, nil)
				tx.SetLiquid(pos, water)
				if got, wet := tx.Liquid(pos); !wet || got != water {
					t.Errorf("fixture did not waterlog end rod: %v, %v", got, wet)
				}
				tx.SetBlock(pos, lichen, nil)
				if got, wet := tx.Liquid(pos); wet != test.keep || wet && got != water {
					t.Errorf("world liquid = %v, %v; want keep = %v", got, wet, test.keep)
				}
			})
		})
	}
}

type liquidCell struct {
	primary, secondary world.Liquid
}

func (liquidCell) Dimensions() [3]int { return [3]int{1, 1, 1} }

func (cell liquidCell) At(int, int, int, func(int, int, int) world.Block) (world.Block, world.Liquid) {
	return cell.primary, cell.secondary
}

func TestBlock_ReplacingPrimaryLiquidWithLichenClearsObsoleteLayer(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	lichen, ok := world.DefaultBlockRegistry.BlockByName("minecraft:glow_lichen", map[string]any{"multi_face_direction_bits": int32(1)})
	if !ok {
		t.Fatal("glow lichen missing from registry")
	}
	pos := cube.Pos{0, 64, 0}
	flowing := Water{Depth: 7}
	w := world.Config{Synchronous: true}.New()
	defer w.Close()
	if err := w.Do(func(tx *world.Tx) {
		tx.SetBlock(pos, flowing, nil)
		view := newPlacementViewForTest(tx)
		view.SetBlock(pos, lichen, nil)
		if got, found := PredictedBlockAt(view.changes, pos, 1); found || !view.known {
			t.Errorf("ordinary flowing water prediction = %v, %v, known %v, want no secondary write", got, found, view.known)
		}

		tx.BuildStructure(pos, liquidCell{primary: flowing, secondary: flowing})
		view = newPlacementViewForTest(tx)
		view.SetBlock(pos, lichen, nil)
		secondary, written := PredictedBlockAt(view.changes, pos, 1)
		if _, air := secondary.(Air); !written || !air {
			t.Errorf("predicted secondary = %v, %v, want air write", secondary, written)
		}
		if got := view.Block(pos); !world.MatchesBuiltState(world.DefaultBlockRegistry, view, pos, lichen, got) {
			t.Errorf("predicted primary = %v, want lichen", got)
		}
		tx.SetBlock(pos, lichen, nil)
		if got, wet := tx.Liquid(pos); wet {
			t.Errorf("unexpected secondary liquid after placing lichen: %v", got)
		}
	}).Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestBlock_MergingSlabClearsSecondaryLiquidAfterPrimaryOnlyWrite(t *testing.T) {
	pos := cube.Pos{0, 64, 0}
	half := Slab{Block: Stone{}}
	double := Slab{Block: Stone{}, Double: true}
	source := Water{Still: true, Depth: 8}
	flowing := Water{Depth: 7}
	primaryOnly := &world.SetOpts{DisableLiquidDisplacement: true}

	w := world.Config{Synchronous: true}.New()
	defer w.Close()
	if err := w.Do(func(tx *world.Tx) {
		tx.SetBlock(pos, half, nil)

		view := newPlacementViewForTest(tx)
		view.SetLiquid(pos, source)
		view.SetBlock(pos, flowing, primaryOnly)
		view.SetBlock(pos, double, nil)
		if _, wet := view.Liquid(pos); wet {
			t.Error("predicted double slab retained water")
		}

		tx.SetLiquid(pos, source)
		tx.SetBlock(pos, flowing, primaryOnly)
		tx.SetBlock(pos, double, nil)
		if _, wet := tx.Liquid(pos); wet {
			t.Error("double slab retained water after a primary-only write")
		}
	}).Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
}

type exactPlacementTestSource struct{ *placementTestSource }

func (s exactPlacementTestSource) SecondaryBlockLoaded(pos cube.Pos) (world.Block, bool) {
	if s.unknown[pos] {
		return nil, false
	}
	if liquid, ok := s.liquids[pos]; ok {
		return liquid, true
	}
	return Air{}, true
}

type legacyBlockTransactionView struct{ world.BlockTransactionView }

type pendingSecondaryTransaction struct {
	*world.Tx
	target cube.Pos
	liquid world.Liquid
}

func (s pendingSecondaryTransaction) SecondaryBlockLoaded(pos cube.Pos) (world.Block, bool) {
	if pos == s.target {
		return s.liquid, true
	}
	return s.Tx.SecondaryBlockLoaded(pos)
}

func TestBlock_PredictionWithLegacyLayerSource(t *testing.T) {
	clicked := cube.Pos{0, 64, 0}
	target := clicked.Side(cube.FaceUp)
	world.DefaultBlockRegistry.Finalize()
	src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{clicked: Stone{}})
	pose := PlacementPose{Position: target.Vec3Centre().Add(mgl64.Vec3{0, 2, 0}), EyeHeight: 1.62}

	stage := newPlacementViewForTest(src)
	complete := world.RunBlockTransaction(legacyBlockTransactionView{stage}, func(tx *world.Tx) {
		changes, known := PredictPlacement(tx, &pose, clicked, cube.FaceUp, mgl64.Vec3{.5, 1, .5}, Cobblestone{})
		if !known || len(changes) != 1 || changes[0].Pos != target {
			t.Errorf("dry legacy prediction = %v, known %v, want one placement", changes, known)
		}
	})
	if !complete {
		t.Error("dry legacy transaction did not complete")
	}

	src.blocks[target] = Water{Depth: 7}
	opts := PlacementPlanOptions{Reach: 5, Faces: []cube.Face{cube.FaceUp}}
	plan, ok := PlanPlacement(src, world.DefaultBlockRegistry, pose, target, Cobblestone{}, Cobblestone{}, opts)
	if !ok {
		t.Error("legacy single-layer source could not plan a solid replacement over water")
	} else {
		assertPlacementChanges(t, plan.Changes,
			PredictedBlockChange{Pos: target, Block: Air{}, Layer: 1},
			PredictedBlockChange{Pos: target, Block: Cobblestone{}},
		)
	}

	src.liquids[target] = Water{Still: true, Depth: 8}
	if changes, known := PredictPlacement(src, &pose, clicked, cube.FaceUp, mgl64.Vec3{.5, 1, .5}, Cobblestone{}); known {
		t.Errorf("prediction with a legacy source and hidden water reported known writes: %v", changes)
	}
	opts.Accept = func(changes []PredictedBlockChange) bool {
		_, writesLayerOne := PredictedBlockAt(changes, target, 1)
		return !writesLayerOne
	}
	if _, ok := PlanPlacement(src, world.DefaultBlockRegistry, pose, target, Cobblestone{}, Cobblestone{}, opts); ok {
		t.Error("legacy plan accepted a write with hidden secondary water")
	}
	exact := exactPlacementTestSource{src}
	if _, ok := PlanPlacement(exact, world.DefaultBlockRegistry, pose, target, Cobblestone{}, Cobblestone{}, opts); ok {
		t.Error("planned placement over a reserved secondary layer")
	}
	w := world.Config{Synchronous: true}.New()
	defer w.Close()
	if err := w.Do(func(tx *world.Tx) {
		tx.SetBlock(clicked, Stone{}, nil)
		tx.SetBlock(target, src.blocks[target], nil)
		pending := pendingSecondaryTransaction{tx, target, src.liquids[target]}
		if _, ok := PlanPlacement(pending, world.DefaultBlockRegistry, pose, target, Cobblestone{}, Cobblestone{}, opts); ok {
			t.Error("planned placement ignored the transaction wrapper's reserved secondary layer")
		}
	}).Wait(context.Background()); err != nil {
		t.Fatal(err)
	}

	stage = newPlacementViewForTest(exact)
	complete = world.RunBlockTransaction(legacyBlockTransactionView{stage}, func(tx *world.Tx) {
		changes, known := PredictPlacement(tx, &pose, clicked, cube.FaceUp, mgl64.Vec3{.5, 1, .5}, Cobblestone{})
		if known {
			t.Errorf("prediction with an opaque secondary layer reported known writes: %v", changes)
		}
	})
	if !complete {
		t.Error("opaque legacy transaction did not complete")
	}

	opts.Accept = nil
	plan, ok = PlanPlacement(exact, world.DefaultBlockRegistry, pose, target, Cobblestone{}, Cobblestone{}, opts)
	if !ok {
		t.Fatal("exact layer source could not plan an unrestricted replacement")
	}
	assertPlacementChanges(t, plan.Changes,
		PredictedBlockChange{Pos: target, Block: Air{}, Layer: 1},
		PredictedBlockChange{Pos: target, Block: Cobblestone{}},
	)
	complete = world.RunBlockTransaction(stage, func(tx *world.Tx) {
		changes, known := PredictPlacement(tx, &pose, clicked, cube.FaceUp, mgl64.Vec3{.5, 1, .5}, Cobblestone{})
		if !known {
			t.Fatal("detached transaction with an exact secondary reader could not predict the placement")
		}
		assertPlacementChanges(t, changes, plan.Changes...)
	})
	if !complete {
		t.Error("exact detached transaction did not complete")
	}
}

type unavailableSecondarySource struct{ PlacementSource }

func (unavailableSecondarySource) SecondaryBlockLoaded(cube.Pos) (world.Block, bool) {
	return nil, false
}

type readsSecondaryPlacement struct{ Cobblestone }

func (readsSecondaryPlacement) UseOnBlock(pos cube.Pos, face cube.Face, _ mgl64.Vec3, tx *world.Tx, _ item.User, _ *item.UseContext) bool {
	if _, loaded := tx.SecondaryBlockLoaded(pos.Side(cube.FaceEast)); !loaded {
		tx.SetBlock(pos.Side(face), Cobblestone{}, &world.SetOpts{DisableLiquidDisplacement: true})
		return true
	}
	return false
}

func TestBlock_PredictionNeedsUnavailableExactLayers(t *testing.T) {
	clicked := cube.Pos{0, 64, 0}
	target := clicked.Side(cube.FaceUp)
	world.DefaultBlockRegistry.Finalize()
	src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{clicked: Stone{}, target: Water{Depth: 7}})
	exact := unavailableSecondarySource{src}
	for _, placed := range []world.Block{Cobblestone{}, readsSecondaryPlacement{}} {
		if changes, known := PredictPlacement(exact, &PlacementPose{}, clicked, cube.FaceUp, mgl64.Vec3{.5, 1, .5}, placed); known {
			t.Errorf("prediction for %T = %v despite unavailable exact layer data", placed, changes)
		}
	}
}

type cachedDryPlacementSource struct{ PlacementSource }

func (cachedDryPlacementSource) Liquid(cube.Pos) (world.Liquid, bool) {
	return Water{Still: true, Depth: 8}, false
}

func TestBlock_PredictionIgnoresUnconfirmedLiquid(t *testing.T) {
	src := cachedDryPlacementSource{newPlacementTestSource(world.Overworld, nil)}
	view := newPlacementViewForTest(src)
	if liquid, wet := view.Liquid(cube.Pos{0, 64, 0}); wet || !view.known {
		t.Fatalf("liquid = %v, %v, known %v, want known dry terrain", liquid, wet, view.known)
	}
}

func TestBlock_PlacementViewSetLiquidUsesVanillaLayer(t *testing.T) {
	pos := cube.Pos{4, 64, 7}
	sourceWater := Water{Still: true, Depth: 8}

	t.Run("air receives primary liquid", func(t *testing.T) {
		view := newPlacementViewForTest(newPlacementTestSource(world.Overworld, nil))
		view.SetLiquid(pos, sourceWater)
		if got := view.Block(pos); got != sourceWater {
			t.Fatalf("primary block = %#v, want source water", got)
		}
		assertPlacementChanges(t, view.changes, PredictedBlockChange{Pos: pos, Block: sourceWater})
	})

	t.Run("replaceable plant retains primary and receives layer one", func(t *testing.T) {
		grass := ShortGrass{}
		view := newPlacementViewForTest(newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{pos: grass}))
		view.SetLiquid(pos, sourceWater)
		if got := view.Block(pos); got != grass {
			t.Fatalf("primary block = %#v, want short grass", got)
		}
		assertPlacementChanges(t, view.changes, PredictedBlockChange{Pos: pos, Block: sourceWater, Layer: 1})
	})

	t.Run("non-displacing solid rejects liquid", func(t *testing.T) {
		view := newPlacementViewForTest(newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{pos: Stone{}}))
		view.SetLiquid(pos, sourceWater)
		if len(view.changes) != 0 {
			t.Fatalf("changes = %#v, want none", view.changes)
		}
	})
}

func TestBlock_PlacementViewHonoursDisabledLiquidDisplacement(t *testing.T) {
	t.Parallel()

	pos := cube.Pos{4, 64, 7}
	water := Water{Still: true, Depth: 8}
	view := newPlacementViewForTest(newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{pos: Slab{Block: Stone{}}}))
	view.src.(*placementTestSource).liquids[pos] = water
	if !world.RunBlockTransaction(view, func(tx *world.Tx) {
		tx.SetBlock(pos, Stone{}, &world.SetOpts{DisableLiquidDisplacement: true})
	}) {
		t.Fatal("supported block write was marked incomplete")
	}
	if got, ok := view.Liquid(pos); !ok || got != water {
		t.Fatalf("liquid = %#v, %v; want preserved secondary water", got, ok)
	}
	assertPlacementChanges(t, view.changes, PredictedBlockChange{Pos: pos, Block: Stone{}})
}

func TestBlock_PlacementViewRejectsWritesOutsideWorldRange(t *testing.T) {
	t.Parallel()

	view := newPlacementViewForTest(newPlacementTestSource(world.Overworld, nil))
	pos := cube.Pos{4, world.Overworld.Range().Max() + 1, 7}
	view.SetBlock(pos, Stone{}, nil)
	view.SetLiquid(pos, Water{Still: true, Depth: 8})
	if len(view.changes) != 0 {
		t.Fatalf("changes = %#v, want no writes outside the world range", view.changes)
	}
}

func TestBlock_PlacementUserUnsupportedOperationsMarkUnknown(t *testing.T) {
	t.Parallel()

	view := newPlacementViewForTest(newPlacementTestSource(world.Overworld, nil))
	user := &placementUser{view: view}
	operations := []struct {
		name string
		call func()
	}{
		{name: "entity handle", call: func() { _ = user.H() }},
		{name: "close", call: func() { _ = user.Close() }},
		{name: "held items", call: func() { _, _ = user.HeldItems() }},
		{name: "set held items", call: func() { user.SetHeldItems(item.Stack{}, item.Stack{}) }},
		{name: "using item", call: func() { _ = user.UsingItem() }},
		{name: "release item", call: user.ReleaseItem},
		{name: "use item", call: user.UseItem},
	}
	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			view.known = true
			func() {
				defer func() {
					if _, ok := recover().(placementUserUnsupported); !ok {
						t.Fatal("unsupported user operation did not raise the prediction sentinel")
					}
				}()
				operation.call()
			}()
			if view.known {
				t.Fatal("unsupported user operation left prediction marked known")
			}
		})
	}
}

func TestBlock_PredictPlacementUnsupportedUserAccessReturnsUnknown(t *testing.T) {
	t.Parallel()

	clicked := cube.Pos{4, 64, 7}
	src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{clicked: Stone{}})
	changes, known := PredictPlacement(src, nil, clicked, cube.FaceUp, mgl64.Vec3{}, placementUnsupportedUserBlock{})
	if known {
		t.Fatalf("prediction using unsupported user state was marked known: changes=%v", changes)
	}
}

type placementUnsupportedUserBlock struct{ Stone }

func (placementUnsupportedUserBlock) UseOnBlock(_ cube.Pos, _ cube.Face, _ mgl64.Vec3, _ *world.Tx, user item.User, _ *item.UseContext) bool {
	_ = user.H().Type()
	return false
}

type placementTestSource struct {
	dim     world.Dimension
	blocks  map[cube.Pos]world.Block
	liquids map[cube.Pos]world.Liquid
	unknown map[cube.Pos]bool
}

func newPlacementTestSource(dim world.Dimension, blocks map[cube.Pos]world.Block) *placementTestSource {
	return &placementTestSource{
		dim: dim, blocks: blocks,
		liquids: make(map[cube.Pos]world.Liquid),
		unknown: make(map[cube.Pos]bool),
	}
}

func newPlacementViewForTest(src PlacementSource) *placementView {
	return &placementView{
		src:   src,
		known: true,
	}
}

func assertPlacementChanges(t *testing.T, got []PredictedBlockChange, want ...PredictedBlockChange) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("changes = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i].Pos != want[i].Pos || got[i].Block != want[i].Block || got[i].Layer != want[i].Layer {
			t.Fatalf("change %d = %#v, want %#v", i, got[i], want[i])
		}
	}
}

func (s *placementTestSource) Range() cube.Range          { return s.dim.Range() }
func (s *placementTestSource) Dimension() world.Dimension { return s.dim }

func (s *placementTestSource) Block(pos cube.Pos) world.Block {
	if b, ok := s.blocks[pos]; ok {
		return b
	}
	return Air{}
}

func (s *placementTestSource) BlockLoaded(pos cube.Pos) (world.Block, bool) {
	if s.unknown[pos] {
		return nil, false
	}
	return s.Block(pos), true
}

func (s *placementTestSource) Liquid(pos cube.Pos) (world.Liquid, bool) {
	if liquid, ok := s.blocks[pos].(world.Liquid); ok {
		return liquid, true
	}
	liquid, ok := s.liquids[pos]
	return liquid, ok
}

func predictPlacement(t *testing.T, src PlacementSource, user *PlacementPose, clickedPos cube.Pos, face cube.Face, clickPos mgl64.Vec3, placed world.Block) []PredictedBlockChange {
	t.Helper()
	changes, known := PredictPlacement(src, user, clickedPos, face, clickPos, placed)
	if !known {
		t.Fatal("prediction unexpectedly depended on unknown world state")
	}
	return changes
}

func TestBlock_PredictPlacementWithoutPose(t *testing.T) {
	t.Parallel()

	clicked := cube.Pos{4, 64, 7}
	src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{clicked: Stone{}})
	if _, known := PredictPlacement(src, nil, clicked, cube.FaceUp, mgl64.Vec3{}, Stone{}); !known {
		t.Fatal("pose-independent placement was unknown without a pose")
	}
	if changes, known := PredictPlacement(src, nil, clicked, cube.FaceUp, mgl64.Vec3{}, Stairs{Block: Stone{}}); known {
		t.Fatalf("rotation-dependent placement was known without a pose: changes=%v", changes)
	}
}
