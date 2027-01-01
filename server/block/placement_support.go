package block

import "github.com/df-mc/dragonfly/server/world"

// NormaliseLayerBlock validates an exact Bedrock layer write. Nil clears the
// layer to air. Primary blocks use layer zero; layer one accepts liquids or air.
func NormaliseLayerBlock(b world.Block, layer uint8) (world.Block, bool) {
	if layer > 1 {
		return nil, false
	}
	if b == nil {
		b = Air{}
	}
	if layer == 0 {
		return b, true
	}
	switch b.(type) {
	case world.Liquid, Air:
		return b, true
	default:
		return nil, false
	}
}

// CanClickToPlace reports whether a standing player can click b to place an
// adjacent block. It excludes activatable blocks and every block
// CanClickToPlaceSneaking excludes.
func CanClickToPlace(b world.Block) bool {
	if _, activatable := b.(Activatable); activatable {
		return false
	}
	return CanClickToPlaceSneaking(b)
}

// CanClickToPlaceSneaking reports whether a sneaking player holding an item can
// click b to place an adjacent block. Sneaking does not activate b, so it
// excludes only air and replaceable blocks whose interaction would instead
// place in the clicked cell.
func CanClickToPlaceSneaking(b world.Block) bool {
	if b == nil {
		return false
	}
	switch b.(type) {
	case Air, Replaceable:
		return false
	default:
		return true
	}
}
