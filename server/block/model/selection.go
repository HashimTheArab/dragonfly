package model

import (
	"github.com/cinnabar-mc/protocolgen/generated/data/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
)

// SelectionBoxes returns the block-local boxes a player can point at. Connected
// models depend on the current neighbours, while a gate's collision shape
// extends above its outline when closed and disappears when open.
func SelectionBoxes(b world.Block, pos cube.Pos, src world.BlockSource) []cube.BBox {
	m := b.Model()
	boxes := OutlineBoxes(m, pos, src)
	if _, gate := m.(FenceGate); !gate && (len(boxes) > 1 || len(boxes) == 1 && boxes[0] != full) {
		return boxes
	}
	props, ok := world.VanillaBlockProperties(b.EncodeBlock())
	if !ok {
		return boxes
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
		return boxes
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
