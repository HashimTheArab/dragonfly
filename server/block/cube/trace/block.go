package trace

import (
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/block/model"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
	"math"
)

// BlockResult is the result of a ray trace collision with a block's model.
type BlockResult struct {
	bb   cube.BBox
	pos  mgl64.Vec3
	face cube.Face

	blockPos cube.Pos
}

// BBox returns the BBox that was collided within the block's model.
func (r BlockResult) BBox() cube.BBox {
	return r.bb
}

// Position ...
func (r BlockResult) Position() mgl64.Vec3 {
	return r.pos
}

// Face returns the hit block face.
func (r BlockResult) Face() cube.Face {
	return r.face
}

// BlockPosition returns the block that was collided with.
func (r BlockResult) BlockPosition() cube.Pos {
	return r.blockPos
}

// BlockIntercept returns the nearest intersection with a block's collision geometry.
func BlockIntercept(pos cube.Pos, src world.BlockSource, b world.Block, start, end mgl64.Vec3) (BlockResult, bool) {
	return interceptBoxes(b.Model().BBox(pos, src), pos, start, end)
}

// BlockSelectionIntercept returns the nearest intersection with a block's targeting outline.
func BlockSelectionIntercept(pos cube.Pos, src world.BlockSource, b world.Block, start, end mgl64.Vec3) (BlockResult, bool) {
	m := b.Model()
	if outline, ok := m.(world.SelectionModel); ok {
		return interceptBoxes([]cube.BBox{outline.SelectionBox()}, pos, start, end)
	}
	return interceptBoxes(m.BBox(pos, src), pos, start, end)
}

func interceptBoxes(bbs []cube.BBox, pos cube.Pos, start, end mgl64.Vec3) (result BlockResult, ok bool) {
	if len(bbs) == 0 {
		return
	}

	var (
		hit  Result
		dist = math.MaxFloat64
	)

	for _, bb := range bbs {
		next, ok := BBoxIntercept(bb.Translate(pos.Vec3()), start, end)
		if !ok {
			continue
		}

		nextDist := next.Position().Sub(start).LenSqr()
		if nextDist < dist {
			hit = next
			dist = nextDist
		}
	}

	if hit == nil {
		return result, false
	}

	return BlockResult{bb: hit.BBox(), pos: hit.Position(), face: hit.Face(), blockPos: pos}, true
}

// BlockIntersects checks if the line segment from start to end intersects the block model of b at pos. Unlike
// BlockIntercept, it only reports whether an intersection exists and does not calculate the closest hit position, face,
// or bounding box.
func BlockIntersects(pos cube.Pos, src world.BlockSource, b world.Block, start, end mgl64.Vec3) bool {
	return blockIntersects(pos, src, b, start, end, false)
}

func blockIntersects(pos cube.Pos, src world.BlockSource, b world.Block, start, end mgl64.Vec3, selection bool) bool {
	m := b.Model()
	if selection {
		if outline, ok := m.(world.SelectionModel); ok {
			return BBoxIntersects(outline.SelectionBox().Translate(pos.Vec3()), start, end)
		}
	}
	switch m.(type) {
	case model.Empty:
		return false
	case model.Solid:
		return BBoxIntersects(cube.Box(0, 0, 0, 1, 1, 1).Translate(pos.Vec3()), start, end)
	}

	return intersectsBoxes(m.BBox(pos, src), pos, start, end)
}

func intersectsBoxes(boxes []cube.BBox, pos cube.Pos, start, end mgl64.Vec3) bool {
	for _, bb := range boxes {
		if BBoxIntersects(bb.Translate(pos.Vec3()), start, end) {
			return true
		}
	}
	return false
}
