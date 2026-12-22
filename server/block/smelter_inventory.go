package block

import (
	"github.com/df-mc/dragonfly/server/item"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

const (
	// SmelterInputSlot holds the items waiting to be smelted.
	SmelterInputSlot = 0
	// SmelterFuelSlot holds unused fuel, or the residue the last fuel left.
	SmelterFuelSlot = 1
	// SmelterProductSlot holds the smelted items.
	SmelterProductSlot = 2
)

// Smelter is a block that smelts items using fuel, such as a furnace, blast furnace or smoker.
type Smelter interface {
	ContainerSizer
	ContainerSlotSource
	// Smelts reports whether the block smelts items with the item.SmeltInfo passed.
	Smelts(info item.SmeltInfo) bool
}

// Smelts reports whether the furnace smelts items with the item.SmeltInfo passed. Furnaces smelt everything smeltable.
func (Furnace) Smelts(info item.SmeltInfo) bool { return !info.Product.Empty() }

// Smelts reports whether the blast furnace smelts items with the item.SmeltInfo passed.
func (BlastFurnace) Smelts(info item.SmeltInfo) bool { return info.Ores && !info.Product.Empty() }

// Smelts reports whether the smoker smelts items with the item.SmeltInfo passed.
func (Smoker) Smelts(info item.SmeltInfo) bool { return info.Food && !info.Product.Empty() }

// ContainerSlotSourceID resolves a furnace slot's stack-request source.
func (Furnace) ContainerSlotSourceID(slot int) (byte, bool) {
	return smelterSlotSourceID(slot, protocol.ContainerFurnaceIngredient)
}

// ContainerSlotSourceID resolves a blast furnace slot's stack-request source.
func (BlastFurnace) ContainerSlotSourceID(slot int) (byte, bool) {
	return smelterSlotSourceID(slot, protocol.ContainerBlastFurnaceIngredient)
}

// ContainerSlotSourceID resolves a smoker slot's stack-request source.
func (Smoker) ContainerSlotSourceID(slot int) (byte, bool) {
	return smelterSlotSourceID(slot, protocol.ContainerSmokerIngredient)
}

// smelterSlotSourceID resolves a smelter slot. Only the source of the input slot differs between smelters.
func smelterSlotSourceID(slot int, input byte) (byte, bool) {
	switch slot {
	case SmelterInputSlot:
		return input, true
	case SmelterFuelSlot:
		return protocol.ContainerFurnaceFuel, true
	case SmelterProductSlot:
		return protocol.ContainerFurnaceResult, true
	default:
		return 0, false
	}
}
