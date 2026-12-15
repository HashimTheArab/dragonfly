package model

import (
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
)

func OutlineBoxes(m world.BlockModel, pos cube.Pos, src world.BlockSource) []cube.BBox {
	if wall, ok := m.(Wall); ok {
		return wall.Outline()
	}
	return m.BBox(pos, src)
}
