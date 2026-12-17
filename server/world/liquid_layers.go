package world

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
