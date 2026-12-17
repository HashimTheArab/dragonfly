package block

import (
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
)

// SnowLayer supplies state, item quantity, replaceability and geometry for layered snow.
type SnowLayer struct {
	// Height is the encoded number of additional layers, from zero to seven.
	Height  int
	Covered bool
}

// EncodeBlock encodes the layered snow's palette state.
func (s SnowLayer) EncodeBlock() (string, map[string]any) {
	return "minecraft:snow_layer", map[string]any{"height": int32(s.Height), "covered_bit": boolByte(s.Covered)}
}

// EncodeItem returns the inventory identity of a snow layer.
func (SnowLayer) EncodeItem() (string, int16) { return "minecraft:snow_layer", 0 }

// PlacementItemCount counts the snow layers represented by this state.
func (s SnowLayer) PlacementItemCount() int { return s.Height + 1 }

// ReplaceableBy reports whether the snow is less than a full block high.
func (s SnowLayer) ReplaceableBy(world.Block) bool { return s.Height < 7 }

// Model returns the geometry for this layer count.
func (s SnowLayer) Model() world.BlockModel { return snowLayerModel(s) }

type snowLayerModel SnowLayer

func (s snowLayerModel) BBox(cube.Pos, world.BlockSource) []cube.BBox {
	if s.Height == 0 {
		return nil
	}
	return []cube.BBox{cube.Box(0, 0, 0, 1, float64(s.Height)/8, 1)}
}

func (s snowLayerModel) SelectionBox() cube.BBox {
	if s.Covered {
		return cube.Box(0, 0, 0, 1, 1, 1)
	}
	return cube.Box(0, 0, 0, 1, float64(s.Height+1)/8, 1)
}

func (s snowLayerModel) FaceSolid(_ cube.Pos, face cube.Face, _ world.BlockSource) bool {
	return face == cube.FaceDown && s.Height > 0
}

// allSnowLayers enumerates the palette states with snow-layer item metadata.
func allSnowLayers() (all []world.BlockType) {
	for height := range 8 {
		for _, covered := range []bool{false, true} {
			all = append(all, SnowLayer{Height: height, Covered: covered})
		}
	}
	return
}
