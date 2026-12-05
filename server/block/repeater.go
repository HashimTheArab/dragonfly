package block

import (
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/block/model"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
)

// Repeater is a redstone repeater. It is placed and configured as in the
// game, but it does not carry a redstone signal.
type Repeater struct {
	flowingWaterDisplacer
	transparent

	// Facing is the side the signal enters from, which faces the player who
	// placed the repeater.
	Facing cube.Direction
	// Delay is the encoded delay, from zero to three.
	Delay   int
	Powered bool
}

// SideClosed ...
func (Repeater) SideClosed(cube.Pos, cube.Pos, *world.Tx) bool {
	return false
}

// NeighbourUpdateTick breaks the repeater when the block below no longer
// holds it up.
func (r Repeater) NeighbourUpdateTick(pos, _ cube.Pos, tx *world.Tx) {
	if !diodeSupported(tx, pos) {
		breakBlock(r, pos, tx)
	}
}

// Model ...
func (Repeater) Model() world.BlockModel { return model.Diode{} }

// BreakInfo ...
func (Repeater) BreakInfo() BreakInfo {
	return newBreakInfo(0, alwaysHarvestable, nothingEffective, oneOf(Repeater{}))
}

// UseOnBlock places the repeater on a solid top face, with its input towards
// the user.
func (r Repeater) UseOnBlock(pos cube.Pos, face cube.Face, _ mgl64.Vec3, tx *world.Tx, user item.User, ctx *item.UseContext) bool {
	pos, _, used := firstReplaceable(tx, pos, face, r)
	if !used || !diodeSupported(tx, pos) {
		return false
	}
	place(tx, pos, Repeater{Facing: user.Rotation().Direction().Opposite()}, user, ctx)
	return placed(ctx)
}

// Activate moves the repeater to its next delay.
func (r Repeater) Activate(pos cube.Pos, _ cube.Face, tx *world.Tx, _ item.User, _ *item.UseContext) bool {
	r.Delay = (r.Delay + 1) % 4
	tx.SetBlock(pos, r, nil)
	return true
}

// WithAmbientState copies whether other is powered, which the circuit decides
// rather than how the repeater was placed.
func (r Repeater) WithAmbientState(other world.Block) (world.Block, bool) {
	o, ok := other.(Repeater)
	if !ok {
		return r, false
	}
	r.Powered = o.Powered
	return r, true
}

// EncodeBlock encodes the repeater's palette state.
func (r Repeater) EncodeBlock() (string, map[string]any) {
	name := "minecraft:unpowered_repeater"
	if r.Powered {
		name = "minecraft:powered_repeater"
	}
	return name, map[string]any{"minecraft:cardinal_direction": r.Facing.String(), "repeater_delay": int32(r.Delay)}
}

// EncodeItem returns the shared item identity of powered and unpowered states.
func (Repeater) EncodeItem() (string, int16) { return "minecraft:repeater", 0 }

// allRepeaters enumerates every repeater state.
func allRepeaters() (all []world.Block) {
	for _, facing := range cube.Directions() {
		for delay := range 4 {
			for _, powered := range []bool{false, true} {
				all = append(all, Repeater{Facing: facing, Delay: delay, Powered: powered})
			}
		}
	}
	return
}

// diodeSupported reports whether a repeater or comparator can stand at pos.
func diodeSupported(tx *world.Tx, pos cube.Pos) bool {
	below := pos.Side(cube.FaceDown)
	if below.OutOfBounds(tx.Range()) {
		return false
	}
	return tx.Block(below).Model().FaceSolid(below, cube.FaceUp, tx)
}
