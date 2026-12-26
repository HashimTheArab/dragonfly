package block

import (
	"slices"
	"testing"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/block/model"
	"github.com/df-mc/dragonfly/server/world"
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
	single := model.SelectionBoxes(fence, pos, src)
	src[pos.Side(cube.FaceEast)] = Stone{}
	connected := model.SelectionBoxes(fence, pos, src)
	if slices.Equal(single, connected) || !slices.Equal(connected, fence.Model().BBox(pos, src)) {
		t.Fatalf("fence lost its east connection: %v -> %v", single, connected)
	}
}
