package block

import (
	"github.com/df-mc/dragonfly/server/block/cube"
)

// HangingSign supplies block identity and actor metadata for every wood
// variant of the hanging sign. Gameplay behaviour and the block-actor NBT codec
// are not implemented.
type HangingSign struct{}

// EncodeBlock returns the oak hanging sign identifier without selecting a
// gameplay state.
func (HangingSign) EncodeBlock() (string, map[string]any) {
	return "minecraft:oak_hanging_sign", nil
}

// BlockActorID returns the Bedrock NBT identifier shared by hanging signs.
func (HangingSign) BlockActorID() string { return "HangingSign" }

// BlockActorAliases returns the hanging sign of every wood from the shared
// vanilla catalog.
func (HangingSign) BlockActorAliases() []string { return catalogNames("_hanging_sign") }

func (HangingSign) EditTarget(src PlacementSource, clicked cube.Pos, face cube.Face) (cube.Pos, bool) {
	if face == cube.FaceUp || clicked.OutOfBounds(src.Range()) {
		return cube.Pos{}, false
	}
	target := clicked.Side(face)
	if target.OutOfBounds(src.Range()) {
		return cube.Pos{}, false
	}
	support, known := src.BlockLoaded(clicked)
	if _, air := support.(Air); !known || air {
		return cube.Pos{}, false
	}
	b, loaded := src.BlockLoaded(target)
	_, empty := b.(Air)
	return target, loaded && empty
}

func (h HangingSign) EncodeEdit(sign Sign) map[string]any {
	return sign.encodeNBT(h.BlockActorID())
}
