package block

import "github.com/df-mc/dragonfly/server/item"

// Smelter is a block that smelts items using fuel: a furnace, blast furnace or smoker.
type Smelter interface {
	ContainerSizer
	ContainerSlotSource
	// Smelts reports whether the block smelts items with the item.SmeltInfo passed.
	Smelts(info item.SmeltInfo) bool
	// ItemsPerFuel returns how many items one unit of the fuel smelts in the block.
	ItemsPerFuel(fuel item.FuelInfo) float64
}

// Smelts reports whether the furnace smelts items with the item.SmeltInfo passed. Furnaces smelt everything smeltable.
func (Furnace) Smelts(info item.SmeltInfo) bool { return !info.Product.Empty() }

// Smelts reports whether the blast furnace smelts items with the item.SmeltInfo passed.
func (BlastFurnace) Smelts(info item.SmeltInfo) bool { return info.Ores && !info.Product.Empty() }

// Smelts reports whether the smoker smelts items with the item.SmeltInfo passed.
func (Smoker) Smelts(info item.SmeltInfo) bool { return info.Food && !info.Product.Empty() }
