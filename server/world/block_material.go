package world

// PlacementItemCounter reports how many inventory items a placed block part
// represents. Zero means another part accounts for the item, or the block is air.
// Blocks without this capability represent one item. This is not a drop count.
type PlacementItemCounter interface {
	PlacementItemCount() int
}

// PlacementItem returns the inventory item and quantity represented by b.
// A nil item leaves the block as an unidentified material. Liquids remain block
// quantities, because flowing cells do not correspond to individual buckets.
// Metadata-only registrations supply item semantics without block behaviour.
func PlacementItem(b Block) (Item, int) {
	if _, liquid := b.(Liquid); liquid {
		return nil, 1
	}
	var source any = b
	if unknown, ok := b.(unknownBlock); ok && unknown.placementItem != nil {
		source = unknown.placementItem
	}
	count := 1
	if counter, ok := source.(PlacementItemCounter); ok {
		count = counter.PlacementItemCount()
	}
	if it, ok := source.(Item); ok {
		return it, count
	}
	name, _ := b.EncodeBlock()
	it, _ := ItemByName(name, 0)
	return it, count
}

// BlockEntityVariant is implemented by Blocks whose placing item chooses a
// variant that only their block entity holds, such as a bed's colour. Every
// variant shares one block state and hash, and EncodeItem tells them apart.
type BlockEntityVariant interface {
	Block
	Item
	NBTer
	// VariantNBT returns the block entity data that holds the variant and
	// nothing else a player adds to the block.
	VariantNBT() map[string]any
	// RecordsVariant reports whether data says which variant was built.
	// DecodeNBT keeps the block's own variant where it does not.
	RecordsVariant(data map[string]any) bool
}

// SamePlacedVariant reports whether actual is the BlockEntityVariant wanted is.
// A wanted block without variants matches any block.
func SamePlacedVariant(wanted, actual Block) bool {
	wantedVariant, ok := wanted.(BlockEntityVariant)
	if !ok {
		return true
	}
	actualVariant, ok := actual.(BlockEntityVariant)
	if !ok {
		return false
	}
	wantedName, wantedMeta := wantedVariant.EncodeItem()
	actualName, actualMeta := actualVariant.EncodeItem()
	return wantedName == actualName && wantedMeta == actualMeta
}
