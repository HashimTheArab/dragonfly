package block

import (
	"math/rand/v2"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/block/model"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
)

type PaleMossCarpet struct {
	transparent
	sourceWaterDisplacer
	UpperPart bool
	North     WallConnectionType
	South     WallConnectionType
	East      WallConnectionType
	West      WallConnectionType
}

func (m PaleMossCarpet) Model() world.BlockModel {
	if m.UpperPart {
		return model.Empty{}
	}
	return model.Carpet{}
}

func (PaleMossCarpet) SideClosed(cube.Pos, cube.Pos, *world.Tx) bool { return false }
func (PaleMossCarpet) HasLiquidDrops() bool                          { return true }
func (PaleMossCarpet) CompostChance() float64                        { return 0.3 }

func (PaleMossCarpet) FlammabilityInfo() FlammabilityInfo {
	return Moss{Pale: true}.FlammabilityInfo()
}

func (m PaleMossCarpet) PlacementItemCount() int {
	if m.UpperPart {
		return 0
	}
	return 1
}

func (m PaleMossCarpet) BreakInfo() BreakInfo {
	drops := oneOf(PaleMossCarpet{})
	if m.UpperPart {
		drops = simpleDrops()
	}
	return newBreakInfo(0.1, alwaysHarvestable, hoeEffective, drops)
}

func (PaleMossCarpet) EncodeItem() (string, int16) { return "minecraft:pale_moss_carpet", 0 }

func (m PaleMossCarpet) EncodeBlock() (string, map[string]any) {
	name, _ := m.EncodeItem()
	return name, map[string]any{
		"upper_block_bit":             boolByte(m.UpperPart),
		"pale_moss_carpet_side_north": m.North.String(),
		"pale_moss_carpet_side_south": m.South.String(),
		"pale_moss_carpet_side_east":  m.East.String(),
		"pale_moss_carpet_side_west":  m.West.String(),
	}
}

func (m PaleMossCarpet) sides() [4]WallConnectionType {
	return [4]WallConnectionType{cube.North: m.North, cube.South: m.South, cube.East: m.East, cube.West: m.West}
}

func (m PaleMossCarpet) DeriveState(pos cube.Pos, src world.BlockSource) world.Block {
	otherFace := cube.FaceUp
	if m.UpperPart {
		otherFace = cube.FaceDown
	}
	other, ok := src.Block(pos.Side(otherFace)).(PaleMossCarpet)
	connected := ok && other.UpperPart != m.UpperPart
	adjacent := other.sides()
	sides := m.sides()
	for _, dir := range cube.Directions() {
		face := dir.Face()
		at := pos.Side(face)
		switch {
		case !src.Block(at).Model().FaceSolid(at, face.Opposite(), src):
			sides[dir] = NoWallConnection()
		case m.UpperPart:
			if !connected || adjacent[dir] == NoWallConnection() {
				sides[dir] = NoWallConnection()
			}
		case connected && adjacent[dir] != NoWallConnection():
			sides[dir] = TallWallConnection()
		default:
			sides[dir] = ShortWallConnection()
		}
	}
	m.North, m.South, m.East, m.West = sides[cube.North], sides[cube.South], sides[cube.East], sides[cube.West]
	return m
}

func (m PaleMossCarpet) NeighbourUpdateTick(pos, _ cube.Pos, tx *world.Tx) {
	if _, air := tx.Block(pos.Side(cube.FaceDown)).(Air); air {
		breakBlock(m, pos, tx)
		return
	}
	updated := m.DeriveState(pos, tx).(PaleMossCarpet)
	if updated == (PaleMossCarpet{UpperPart: true}) {
		breakBlockNoDrops(m, pos, tx)
	} else if m != updated {
		tx.SetBlock(pos, updated, nil)
	}
}

func (m PaleMossCarpet) UseOnBlock(pos cube.Pos, face cube.Face, _ mgl64.Vec3, tx *world.Tx, user item.User, ctx *item.UseContext) bool {
	pos, _, ok := firstReplaceable(tx, pos, face, m)
	if !ok || m.UpperPart {
		return false
	}
	if _, air := tx.Block(pos.Side(cube.FaceDown)).(Air); air {
		return false
	}
	base := m.DeriveState(pos, tx).(PaleMossCarpet)
	place(tx, pos, base, user, ctx)
	if placed(ctx) && base != (PaleMossCarpet{}) {
		tx.ScheduleBlockUpdate(pos, base, 0)
	}
	return placed(ctx)
}

// ScheduledTick grows the optional upper fronds after the predictable carpet placement.
func (m PaleMossCarpet) ScheduledTick(pos cube.Pos, tx *world.Tx, r *rand.Rand) {
	if !m.UpperPart {
		growPaleMoss(pos, tx, r)
	}
}

func growPaleMoss(pos cube.Pos, tx *world.Tx, r *rand.Rand) bool {
	above := pos.Side(cube.FaceUp)
	if above.OutOfBounds(tx.Range()) {
		return false
	}
	existing := tx.Block(above)
	if _, air := existing.(Air); !air {
		if c, ok := existing.(PaleMossCarpet); !ok || !c.UpperPart || r != nil {
			return false
		}
	}
	side := func() WallConnectionType {
		if r != nil && r.IntN(2) == 0 {
			return NoWallConnection()
		}
		return ShortWallConnection()
	}
	upper := PaleMossCarpet{UpperPart: true, North: side(), South: side(), East: side(), West: side()}.DeriveState(above, tx).(PaleMossCarpet)
	if upper == (PaleMossCarpet{UpperPart: true}) || upper == existing {
		return false
	}
	tx.SetBlock(above, upper, nil)
	return true
}

func (m PaleMossCarpet) BoneMeal(pos cube.Pos, tx *world.Tx) item.BoneMealResult {
	if m.UpperPart {
		pos = pos.Side(cube.FaceDown)
	}
	if growPaleMoss(pos, tx, nil) {
		return item.BoneMealResultSmall
	}
	return item.BoneMealResultNone
}

func allPaleMossCarpets() (blocks []world.Block) {
	types := WallConnectionTypes()
	for _, north := range types {
		for _, south := range types {
			for _, east := range types {
				for _, west := range types {
					m := PaleMossCarpet{North: north, South: south, East: east, West: west}
					blocks = append(blocks, m)
					m.UpperPart = true
					blocks = append(blocks, m)
				}
			}
		}
	}
	return
}
