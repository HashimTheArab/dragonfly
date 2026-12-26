package model

import (
	"slices"

	"github.com/cinnabar-mc/protocolgen/generated/data/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
)

// SelectionBoxes returns the block-local boxes a player can point at. The
// caller can retain and modify the returned slice.
func SelectionBoxes(b world.Block, pos cube.Pos, src world.BlockSource) []cube.BBox {
	m := b.Model()
	boxes := OutlineBoxes(m, pos, src)
	switch m.(type) {
	case Fence, *Fence:
		if _, ok := world.VanillaBlockProperties(b.EncodeBlock()); ok {
			for i, box := range boxes {
				boxes[i] = box.ExtendTowards(cube.FaceUp, 1-fenceHeight)
			}
		}
		return boxes
	case Solid, *Solid, FenceGate, *FenceGate, SoulSand, *SoulSand, Mud, *Mud:
	default:
		if len(boxes) != 0 && !world.IsUnknownBlock(b) {
			return slices.Clone(boxes)
		}
	}
	props, ok := world.VanillaBlockProperties(b.EncodeBlock())
	if !ok {
		return slices.Clone(boxes)
	}
	outline, known := selectionShape(props.OutlineShape)
	if len(outline) == 0 {
		collision, available := selectionShape(props.CollisionShape)
		outline, known = collision, known || available
	}
	if !known {
		outline, known = selectionShape(props.VisualShape)
	}
	if !known {
		return slices.Clone(boxes)
	}
	return outline
}

func selectionShape(index uint16) ([]cube.BBox, bool) {
	shape, ok := block.Shape(index)
	boxes := make([]cube.BBox, 0, len(shape))
	for _, box := range shape {
		for i, v := range box {
			box[i] = max(0, min(1, v))
		}
		if box[3] > box[0] && box[4] > box[1] && box[5] > box[2] {
			boxes = append(boxes, cube.Box(float64(box[0]), float64(box[1]), float64(box[2]), float64(box[3]), float64(box[4]), float64(box[5])))
		}
	}
	return boxes, ok
}
