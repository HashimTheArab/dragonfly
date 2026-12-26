package block

import (
	"slices"
	"testing"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/block/cube/trace"
	"github.com/df-mc/dragonfly/server/block/model"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
)

// airSource is a block source of air everywhere.
type airSource struct{}

func (airSource) Block(cube.Pos) world.Block { return Air{} }

// Every registered block state has a model as it is, before any block-entity
// data is decoded into it.
func TestRegisteredStatesHaveModels(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	for _, b := range world.Blocks() {
		func() {
			defer func() {
				if r := recover(); r != nil {
					name, _ := b.EncodeBlock()
					t.Errorf("%s (%T): Model().BBox panicked: %v", name, b, r)
				}
			}()
			_ = b.Model().BBox(cube.Pos{}, airSource{})
		}()
	}
}

func TestSelectionBoxes(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	chest, ok := world.BlockByName("minecraft:trapped_chest", map[string]any{"minecraft:cardinal_direction": "north"})
	if !ok {
		t.Fatal("missing trapped chest")
	}
	gate := WoodFenceGate{Wood: OakWood(), Facing: cube.North}
	open := gate
	open.Open = true
	for _, tt := range []struct {
		name   string
		b      world.Block
		height float32
	}{
		{"trapped chest", chest, 0.95},
		{"soul sand", SoulSand{}, 1},
		{"mud", Mud{}, 1},
		{"standing torch", Torch{Facing: cube.FaceDown, Type: NormalFire()}, 0.6},
		{"closed gate", gate, 1},
		{"open gate", open, 1},
		{"custom block", selectionCustomBlock{}, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := model.SelectionBoxes(tt.b, cube.Pos{}, airSource{})
			if len(got) != 1 || got[0].Max()[1] != float64(tt.height) {
				t.Fatalf("got %v, want one box of height %v", got, tt.height)
			}
		})
	}
}

type selectionCustomBlock struct{ Stone }

func (selectionCustomBlock) EncodeBlock() (string, map[string]any) { return "custom:stone", nil }

func TestSelectionBoxes_FenceConnections(t *testing.T) {
	fence := WoodFence{Wood: OakWood()}
	pos := cube.Pos{3, 4, 5}
	src := blockSource{}
	post := cube.Box(0.375, 0, 0.375, 0.625, 1, 0.625)
	east := cube.Box(0.375, 0, 0.375, 1, 1, 0.625)
	north := cube.Box(0.375, 0, 0, 0.625, 1, 0.625)

	t.Run("ray above the post", func(t *testing.T) {
		origin := pos.Vec3()
		start := origin.Add(mgl64.Vec3{-0.25, 0.8, 0.5})
		end := origin.Add(mgl64.Vec3{1.25, 1.5, 0.5})
		if !trace.BlockIntersects(pos, src, fence, start, end) {
			t.Fatal("the existing block ray should still hit the fence hull")
		}
		for _, box := range model.SelectionBoxes(fence, pos, src) {
			if trace.BBoxIntersects(box.Translate(origin), start, end) {
				t.Fatalf("selection hit above the visible fence: %v", box)
			}
		}
	})

	if got := model.SelectionBoxes(fence, pos, src); !slices.Equal(got, []cube.BBox{post}) {
		t.Errorf("isolated fence selection = %v, want %v", got, post)
	}
	src[pos.Side(cube.FaceEast)] = Stone{}
	if got := model.SelectionBoxes(fence, pos, src); !slices.Equal(got, []cube.BBox{east}) {
		t.Errorf("east-connected fence selection = %v, want %v", got, east)
	}
	src[pos.Side(cube.FaceNorth)] = Stone{}
	want := []cube.BBox{east, north}
	if got := model.SelectionBoxes(fence, pos, src); !slices.Equal(got, want) {
		t.Errorf("corner fence selection = %v, want %v", got, want)
	}
	eastHull := east.ExtendTowards(cube.FaceUp, 0.5)
	northHull := north.ExtendTowards(cube.FaceUp, 0.5)
	hull := []cube.BBox{eastHull, northHull}
	if got := fence.Model().BBox(pos, src); !slices.Equal(got, hull) {
		t.Errorf("fence collision = %v, want %v", got, hull)
	}
	if got := model.OutlineBoxes(fence.Model(), pos, src); !slices.Equal(got, hull) {
		t.Errorf("model-only fence outline = %v, want %v", got, hull)
	}
}

type selectionCachedBlock struct {
	world.Block
	geometry selectionCachedModel
}

func (b selectionCachedBlock) Model() world.BlockModel { return b.geometry }

type selectionCachedModel struct {
	model.Solid
	boxes []cube.BBox
}

func (m selectionCachedModel) BBox(cube.Pos, world.BlockSource) []cube.BBox { return m.boxes }

func TestSelectionBoxes_OwnsModelStorage(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	moving, ok := world.BlockByName("minecraft:moving_block", nil)
	if !ok {
		t.Fatal("missing moving block")
	}
	for _, tt := range []struct {
		name  string
		block world.Block
		box   cube.BBox
	}{
		{"full moving block", moving, cube.Box(0, 0, 0, 1, 1, 1)},
		{"moving block", moving, cube.Box(0, 0, 0, 0.75, 1, 1)},
		{"partial model", selectionCustomBlock{}, cube.Box(0, 0, 0, 1, 0.5, 1)},
		{"unknown full model", selectionCustomBlock{}, cube.Box(0, 0, 0, 1, 1, 1)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			storage := []cube.BBox{tt.box}
			b := selectionCachedBlock{Block: tt.block, geometry: selectionCachedModel{boxes: storage}}
			pos, src := cube.Pos{3, 4, 5}, airSource{}
			got := model.SelectionBoxes(b, pos, src)
			if !slices.Equal(got, []cube.BBox{tt.box}) {
				t.Fatalf("selection = %v, want %v", got, tt.box)
			}
			got[0] = got[0].Translate(pos.Vec3())
			if storage[0] != tt.box {
				t.Errorf("translating the selection changed the model storage to %v", storage[0])
			}
			translated := got[0]
			storage[0] = cube.Box(0.25, 0, 0, 1, 0.75, 1)
			next := model.SelectionBoxes(b, pos.Side(cube.FaceEast), src)
			if !slices.Equal(next, storage) {
				t.Errorf("next selection = %v, want %v", next, storage)
			}
			if got[0] != translated {
				t.Errorf("reusing the model storage changed the first selection to %v", got[0])
			}
		})
	}
}
