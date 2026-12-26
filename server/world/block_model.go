package world

import (
	sharedblock "github.com/cinnabar-mc/protocolgen/generated/data/block"
	"github.com/df-mc/dragonfly/server/block/cube"
)

// BlockModel represents the model of a block. These models specify the ways a block can be collided with and
// whether specific faces are solid wrt. being able to, for example, place torches onto those sides.
type BlockModel interface {
	// BBox returns the bounding boxes that a block with this model can be collided with.
	BBox(pos cube.Pos, s BlockSource) []cube.BBox
	// FaceSolid checks if a specific face of a block at the position in a world passed is solid. Blocks may
	// be attached to these faces.
	FaceSolid(pos cube.Pos, face cube.Face, s BlockSource) bool
}

// SelectionModel supplies a fixed, block-local targeting box distinct from collision.
type SelectionModel interface {
	SelectionBox() cube.BBox
}

type selectionOnlyModel uint16

func (selectionOnlyModel) BBox(cube.Pos, BlockSource) []cube.BBox { return nil }

func (selectionOnlyModel) FaceSolid(cube.Pos, cube.Face, BlockSource) bool { return false }

func (m selectionOnlyModel) SelectionBox() cube.BBox {
	boxes, _ := sharedblock.Shape(uint16(m))
	box := boxes[0]
	return cube.Box(float64(box[0]), float64(box[1]), float64(box[2]), float64(box[3]), float64(box[4]), float64(box[5]))
}

// unknownModel is the model used for unknown blocks. It is the equivalent of a fully solid model.
type unknownModel struct{}

// BBox ...
func (u unknownModel) BBox(cube.Pos, BlockSource) []cube.BBox {
	return []cube.BBox{cube.Box(0, 0, 0, 1, 1, 1)}
}

// FaceSolid ...
func (u unknownModel) FaceSolid(cube.Pos, cube.Face, BlockSource) bool {
	return true
}
