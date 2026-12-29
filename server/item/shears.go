package item

import (
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
)

// Shears is a tool used to shear sheep, mine a few types of blocks, and carve pumpkins.
type Shears struct{}

// UseOnBlock ...
func (s Shears) UseOnBlock(pos cube.Pos, face cube.Face, _ mgl64.Vec3, tx *world.Tx, _ User, ctx *UseContext) bool {
	res, ok := s.ChangedBlock(tx, pos, face, tx.Block(pos))
	if !ok {
		return false
	}
	// TODO: Drop pumpkin seeds.
	tx.SetBlock(pos, res, nil)
	ctx.DamageItem(1)
	return true
}

// ChangedBlock returns what b becomes when it is carved. Pumpkins can only be
// carved when one of the horizontal faces is clicked.
func (Shears) ChangedBlock(_ world.BlockSource, _ cube.Pos, face cube.Face, b world.Block) (world.Block, bool) {
	c, ok := b.(carvable)
	if !ok || face == cube.FaceUp || face == cube.FaceDown {
		return nil, false
	}
	return c.Carve(face)
}

// carvable represents a block that may be carved by using shears on it.
type carvable interface {
	// Carve returns the resulting block of carving this block. If carving it has no result, Carve returns false.
	Carve(f cube.Face) (world.Block, bool)
}

// ToolType ...
func (s Shears) ToolType() ToolType {
	return TypeShears
}

// HarvestLevel ...
func (s Shears) HarvestLevel() int {
	return 1
}

// ShearsMineable is implemented by blocks that shears mine faster than a bare hand.
type ShearsMineable interface {
	// ShearsMiningSpeed returns the speed shears mine the block at.
	ShearsMiningSpeed() float64
}

// BaseMiningEfficiency returns the speed the block passed names for shears, or 1 if it names none.
func (s Shears) BaseMiningEfficiency(b world.Block) float64 {
	if m, ok := b.(ShearsMineable); ok {
		return m.ShearsMiningSpeed()
	}
	return 1
}

// DurabilityInfo ...
func (s Shears) DurabilityInfo() DurabilityInfo {
	return DurabilityInfo{
		MaxDurability:    238,
		BrokenItem:       simpleItem(Stack{}),
		AttackDurability: 0,
		BreakDurability:  1,
	}
}

// MaxCount ...
func (s Shears) MaxCount() int {
	return 1
}

// EncodeItem ...
func (s Shears) EncodeItem() (name string, meta int16) {
	return "minecraft:shears", 0
}
