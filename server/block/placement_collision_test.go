package block

import (
	"maps"
	"slices"
	"testing"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/block/cube/trace"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
)

func TestPlacementModel_ObstructedByTypeAndTouchingBounds(t *testing.T) {
	solid := placementTestEntityType{name: "minecraft:player"}
	passable := placementTestPassableType{placementTestEntityType{name: "minecraft:item"}}
	for _, test := range []struct {
		name       string
		typ        world.EntityType
		bounds     cube.BBox
		obstructed bool
	}{
		{name: "solid inside", typ: solid, bounds: cube.Box(0.1, 64, 0.1, 0.9, 65.8, 0.9), obstructed: true},
		{name: "unregistered inside", bounds: cube.Box(0.1, 64, 0.1, 0.9, 65.8, 0.9), obstructed: true},
		{name: "passable inside", typ: passable, bounds: cube.Box(0.1, 64, 0.1, 0.9, 65.8, 0.9)},
		{name: "standing on block", typ: solid, bounds: cube.Box(0.1, 65, 0.1, 0.9, 66.8, 0.9)},
		{name: "touching side", typ: solid, bounds: cube.Box(1, 64, 0.1, 1.8, 65.8, 0.9)},
		{name: "within tolerance", typ: solid, bounds: cube.Box(0.99999, 64, 0.1, 1.8, 65.8, 0.9)},
		{name: "past tolerance", typ: solid, bounds: cube.Box(0.999, 64, 0.1, 1.8, 65.8, 0.9), obstructed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			model := world.NewPlacementModel(nil, cube.Pos{0, 64, 0}, Stone{})
			if got := model.Obstructed(world.PlacementActor{Type: test.typ, Bounds: test.bounds}); got != test.obstructed {
				t.Fatalf("obstructed = %v, want %v", got, test.obstructed)
			}
		})
	}
}

// placementTestEntityType is a minimal world.EntityType for placement collision rules.
type placementTestEntityType struct{ name string }

func (placementTestEntityType) Open(*world.Tx, *world.EntityHandle, *world.EntityData) world.Entity {
	return nil
}
func (t placementTestEntityType) EncodeEntity() string                      { return t.name }
func (placementTestEntityType) BBox(world.Entity) cube.BBox                 { return cube.BBox{} }
func (placementTestEntityType) DecodeNBT(map[string]any, *world.EntityData) {}
func (placementTestEntityType) EncodeNBT(*world.EntityData) map[string]any  { return nil }

// placementTestPassableType is an entity type that never obstructs placement.
type placementTestPassableType struct{ placementTestEntityType }

func (placementTestPassableType) PassableByPlacement() bool { return true }

func TestCanReplace_UsesBlockRule(t *testing.T) {
	for _, test := range []struct {
		name    string
		current world.Block
		with    world.Block
		want    bool
	}{
		{name: "air", current: Air{}, with: Stone{}, want: true},
		{name: "plant", current: ShortGrass{}, with: Stone{}, want: true},
		{name: "solid", current: Stone{}, with: Stone{}},
		{name: "missing current", with: Stone{}},
		{name: "missing material", current: Air{}},
		{name: "leaf litter", current: paletteBlock(t, "minecraft:leaf_litter"), with: Stone{}, want: true},
		{name: "leaf litter by water", current: paletteBlock(t, "minecraft:leaf_litter"), with: Water{Depth: 8}},
		{name: "partial snow by water", current: snowState(t, 0), with: Water{Depth: 8}},
		{name: "leaf litter by itself", current: paletteBlock(t, "minecraft:leaf_litter"), with: paletteBlock(t, "minecraft:leaf_litter")},
		{name: "leaf litter by another unknown block", current: paletteBlock(t, "minecraft:leaf_litter"), with: paletteBlock(t, "minecraft:trapped_chest"), want: true},
		{name: "one snow layer", current: snowState(t, 0), with: Stone{}, want: true},
		{name: "seven snow layers", current: snowState(t, 6), with: Stone{}, want: true},
		{name: "full snow stack", current: snowState(t, 7), with: Stone{}},
		{name: "snow by more snow", current: snowState(t, 0), with: snowState(t, 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := world.CanReplace(test.current, test.with); got != test.want {
				t.Fatalf("can replace = %v, want %v", got, test.want)
			}
		})
	}
}

// paletteBlock returns the first registered state of the block named.
func paletteBlock(t *testing.T, name string) world.Block {
	t.Helper()
	world.DefaultBlockRegistry.Finalize()
	for _, b := range world.DefaultBlockRegistry.Blocks() {
		if got, _ := b.EncodeBlock(); got == name {
			return b
		}
	}
	t.Fatalf("missing block %s", name)
	return nil
}

func snowState(t *testing.T, height int) world.Block {
	t.Helper()
	world.DefaultBlockRegistry.Finalize()
	b, ok := world.BlockByName(SnowLayer{Height: height}.EncodeBlock())
	if !ok {
		t.Fatalf("missing snow state %d", height)
	}
	return b
}

func TestPlacementModel_DoesNotModifyBlockModelBoxes(t *testing.T) {
	localBox := cube.Box(0, 0, 0, 1, 0.5, 1)
	block := placementTestCachedModel{boxes: &[1]cube.BBox{localBox}}
	first, second := cube.Pos{1, 64, 1}, cube.Pos{3, 64, 3}
	a := world.NewPlacementModel(nil, first, block)
	b := world.NewPlacementModel(nil, second, block)
	if block.boxes[0] != localBox || a[0] != localBox.Translate(first.Vec3()) || b[0] != localBox.Translate(second.Vec3()) {
		t.Fatalf("local boxes = %v, first placement = %v, second placement = %v", block.boxes, a, b)
	}
}

type placementTestCachedModel struct {
	Stone
	boxes *[1]cube.BBox
}

func (b placementTestCachedModel) Model() world.BlockModel { return b }

func (b placementTestCachedModel) BBox(cube.Pos, world.BlockSource) []cube.BBox { return b.boxes[:] }

func (placementTestCachedModel) FaceSolid(cube.Pos, cube.Face, world.BlockSource) bool {
	return false
}

func TestSnowLayer_CollisionAndSelection(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	pos := cube.Pos{}
	for _, state := range allSnowLayers() {
		layer := state.(SnowLayer)
		b, ok := world.BlockByName(layer.EncodeBlock())
		if !ok {
			t.Fatalf("missing snow state %+v", layer)
		}
		model := b.Model()
		var collision []cube.BBox
		if layer.Height > 0 {
			collision = []cube.BBox{cube.Box(0, 0, 0, 1, float64(layer.Height)/8, 1)}
		}
		if got := model.BBox(pos, nil); !slices.Equal(got, collision) {
			t.Errorf("snow %+v collision = %v, want %v", layer, got, collision)
		}
		outline, ok := model.(world.SelectionModel)
		if !ok {
			t.Fatalf("snow %+v has no selection outline", layer)
		}
		want := cube.Box(0, 0, 0, 1, float64(layer.Height+1)/8, 1)
		if layer.Covered {
			want = cube.Box(0, 0, 0, 1, 1, 1)
		}
		if got := outline.SelectionBox(); got != want {
			t.Errorf("snow %+v outline = %v, want %v", layer, got, want)
		}
		start, end := mgl64.Vec3{0.5, 2, 0.5}, mgl64.Vec3{0.5, -1, 0.5}
		if _, hit := trace.BlockCollisionIntercept(pos, nil, b, start, end); hit != (layer.Height > 0) {
			t.Errorf("snow %+v collision ray hit = %v", layer, hit)
		}
		if hit, ok := trace.BlockSelectionIntercept(pos, nil, b, start, end); !ok || hit.Position().Y() != want.Max().Y() {
			t.Errorf("snow %+v targeting ray hit = %v at %v", layer, ok, hit.Position())
		}
	}
}

func TestGlowLichen_SelectionReachAndCollision(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	lichen, ok := world.BlockByName("minecraft:glow_lichen", map[string]any{"multi_face_direction_bits": int32(1)})
	if !ok {
		t.Fatal("missing floor lichen")
	}
	pos := cube.Pos{0, 63, 0}
	far, near := mgl64.Vec3{0.5, 68.12, 0.5}, mgl64.Vec3{0.5, 67.42, 0.5}
	down := mgl64.Vec3{0, -5, 0}
	if _, ok := trace.BlockSelectionIntercept(pos, nil, lichen, far, far.Add(down)); ok {
		t.Fatal("selection reached the lichen too early")
	}
	hit, ok := trace.BlockSelectionIntercept(pos, nil, lichen, near, near.Add(down))
	if !ok || hit.Face() != cube.FaceUp || hit.Position().Y() != 63+1.0/16 {
		t.Fatalf("selection hit = %v, %v; want the lichen surface", hit, ok)
	}
	if _, ok := trace.BlockCollisionIntercept(pos, nil, lichen, near, near.Add(down)); ok {
		t.Fatal("collision ray hit the lichen")
	}
}

// TestCanReplace_UnknownBlocks fails when a listed block leaves the palette or
// gains an implementation, which must then carry the rule itself.
func TestCanReplace_UnknownBlocks(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	replaceable := map[string]bool{}
	for _, b := range world.DefaultBlockRegistry.Blocks() {
		if world.IsUnknownBlock(b) && world.CanReplace(b, Stone{}) {
			if CanClickToPlace(b) {
				t.Errorf("a click on %v places in its own cell", b)
			}
			name, _ := b.EncodeBlock()
			replaceable[name] = true
		}
	}
	want := []string{
		"minecraft:bubble_column", "minecraft:bush", "minecraft:crimson_roots", "minecraft:glow_lichen",
		"minecraft:leaf_litter", "minecraft:resin_clump", "minecraft:seagrass", "minecraft:short_dry_grass",
		"minecraft:snow_layer", "minecraft:tall_dry_grass", "minecraft:warped_roots",
	}
	if got := slices.Sorted(maps.Keys(replaceable)); !slices.Equal(got, want) {
		t.Fatalf("replaceable unknown blocks = %v, want %v", got, want)
	}
	if !CanClickToPlace(paletteBlock(t, "minecraft:cartography_table")) {
		t.Fatal("a solid unknown block must support a placement")
	}
}
