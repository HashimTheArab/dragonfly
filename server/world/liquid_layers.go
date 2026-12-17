package world

import "github.com/df-mc/dragonfly/server/block/cube"

// LiquidFromLayers resolves the first liquid in the primary and secondary
// Bedrock block layers. read must distinguish unavailable blocks from air.
// An unavailable layer stops the query; a primary liquid never reads secondary.
func LiquidFromLayers(read func(layer uint8) (Block, bool)) (Liquid, bool) {
	for layer := uint8(0); layer < 2; layer++ {
		b, known := read(layer)
		if !known {
			return nil, false
		}
		if liquid, ok := b.(Liquid); ok {
			return liquid, true
		}
	}
	return nil, false
}

// SecondaryBlockFromSource reads layer one. Without an exact layer reader,
// it assumes a primary liquid occupies a single-layer cell. Other primary
// blocks use Liquid to look for a secondary liquid. A nil block with true
// means the fallback found or assumed no secondary block.
func SecondaryBlockFromSource(src interface {
	LiquidSource
	BlockLoaded(cube.Pos) (Block, bool)
}, pos cube.Pos) (Block, bool) {
	if exact, ok := src.(SecondaryBlockSource); ok {
		return exact.SecondaryBlockLoaded(pos)
	}
	primary, loaded := src.BlockLoaded(pos)
	if !loaded {
		return nil, false
	}
	if _, liquid := primary.(Liquid); liquid {
		return nil, true
	}
	if secondary, present := src.Liquid(pos); present {
		return secondary, true
	}
	return nil, true
}

// SecondaryLiquidChange reports the layer-one write required when placing
// placed over existing blocks. A nil replacement clears the secondary layer.
// Air in the previous secondary layer is represented by nil.
func SecondaryLiquidChange(placed, primary, secondary Block) (Liquid, bool) {
	if displacer, ok := LiquidDisplacerOf(placed); ok {
		if liquid, ok := primary.(Liquid); ok && displacer.CanDisplace(liquid) {
			return liquid, true
		}
		if liquid, ok := secondary.(Liquid); ok {
			return nil, !displacer.CanDisplace(liquid)
		}
		if _, implemented := placed.(LiquidDisplacer); implemented {
			return nil, false
		}
	}
	return nil, secondary != nil
}
