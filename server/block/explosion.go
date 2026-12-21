package block

import (
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/block/cube/trace"
	"github.com/df-mc/dragonfly/server/block/model"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/df-mc/dragonfly/server/world/particle"
	"github.com/df-mc/dragonfly/server/world/sound"
	"github.com/go-gl/mathgl/mgl64"
)

// ExplosionConfig is the configuration for an explosion. The sound, particle, item drop chance and more can all be
// configured through this configuration. The position and size come from the world.ExplosionSource passed to Explode.
type ExplosionConfig struct {
	// RandSource is the source to use for the explosion "randomness". If set
	// to nil, RandSource defaults to a `rand.PCG`source seeded with
	// `time.Now().UnixNano()`.
	RandSource rand.Source
	// SpawnFire will cause the explosion to randomly start fires in 1/3 of all destroyed air blocks that are
	// above opaque blocks.
	SpawnFire bool
	// SuppressUnderwaterImpact prevents the explosion from affecting entities through liquid layers. Bedrock Edition
	// applies this to every explosion.
	SuppressUnderwaterImpact bool
	// ItemDropChance specifies how item drops should be handled. By default,
	// the item drop chance is 1/Size. If negative, no items will be dropped by
	// the explosion. If set to 1 or higher, all items are dropped.
	ItemDropChance float64

	// Sound is the sound to play when the explosion is created. If set to nil, this will default to the sound of a
	// regular explosion.
	Sound world.Sound
	// Particle is the particle to spawn when the explosion is created. If set to nil, this will default to the particle
	// of a regular huge explosion.
	Particle world.Particle
}

// ExplodableEntity represents an entity that can be exploded.
type ExplodableEntity interface {
	// Explode is called when an explosion occurs. The entity can react using the source and impact provided.
	Explode(src world.ExplosionSource, impact float64)
}

// Explodable represents a block that can be exploded.
type Explodable interface {
	// Explode is called when an explosion occurs. The block can react using the source passed.
	Explode(src world.ExplosionSource, pos cube.Pos, tx *world.Tx)
}

type explosionBlockInfo struct {
	resistance float64
	flags      uint8
}

const (
	explosionBlockResists uint8 = 1 << iota
	explosionBlockStopsRay
	explosionBlockAffected
)

const (
	// explosionMinForce and explosionMaxForce bound the blast force a ray starts with, per unit of explosion size.
	explosionMinForce, explosionMaxForce = 0.7, 1.3
	// explosionRayStep is the distance a ray moves before it loses force again.
	explosionRayStep = 0.3
)

// rays ...
var rays = make([]mgl64.Vec3, 0, 1352)

// init ...
func init() {
	for x := 0.0; x < 16; x++ {
		for y := 0.0; y < 16; y++ {
			for z := 0.0; z < 16; z++ {
				if x != 0 && x != 15 && y != 0 && y != 15 && z != 0 && z != 15 {
					continue
				}
				rays = append(rays, mgl64.Vec3{x/15*2 - 1, y/15*2 - 1, z/15*2 - 1}.Normalize().Mul(explosionRayStep))
			}
		}
	}
}

// Explode performs the explosion as specified by the configuration.
func (c ExplosionConfig) Explode(tx *world.Tx, src world.ExplosionSource) {
	if c.Sound == nil {
		c.Sound = sound.Explosion{}
	}
	if c.Particle == nil {
		c.Particle = particle.HugeExplosion{}
	}
	if c.RandSource == nil {
		t := uint64(time.Now().UnixNano())
		c.RandSource = rand.NewPCG(t, t)
	}
	size, explosionPos := src.Size(), src.Position()
	if c.ItemDropChance == 0 {
		c.ItemDropChance = 1.0 / size
	}

	r, d := rand.New(c.RandSource), size*2
	box := cube.Box(
		math.Floor(explosionPos[0]-d-1),
		math.Floor(explosionPos[1]-d-1),
		math.Floor(explosionPos[2]-d-1),
		math.Ceil(explosionPos[0]+d+1),
		math.Ceil(explosionPos[1]+d+1),
		math.Ceil(explosionPos[2]+d+1),
	)

	affectedEntities := make([]world.Entity, 0, 32)
	for e := range tx.EntitiesWithin(box.Grow(2)) {
		pos := e.Position()
		dist := pos.Sub(explosionPos).Len()
		if dist > d || dist == 0 {
			continue
		}

		affectedEntities = append(affectedEntities, e)
	}

	estimatedBlocks := max(32, min(4096, int(size*size*size*16)))
	if _, ok := tx.Liquid(cube.PosFromVec3(explosionPos)); ok {
		// Liquids such as water stop a regular TNT blast at the source, so avoid reserving space for a full blast.
		estimatedBlocks = 32
	}
	affectedBlocks := make([]cube.Pos, 0, estimatedBlocks)
	blockCache := make(map[cube.Pos]explosionBlockInfo, estimatedBlocks)
	for _, ray := range rays {
		pos := explosionPos
		for blastForce := size * (explosionMinForce + r.Float64()*(explosionMaxForce-explosionMinForce)); blastForce > 0.0; blastForce -= 0.225 {
			current := cube.PosFromVec3(pos)
			info, ok := blockCache[current]
			if !ok {
				currentBlock := tx.Block(current)
				if l, ok := tx.Liquid(current); ok {
					info.resistance = l.BlastResistance()
					info.flags = explosionBlockResists
				} else if i, ok := currentBlock.(Breakable); ok {
					info.resistance = i.BreakInfo().BlastResistance
					info.flags = explosionBlockResists
				} else if _, ok = currentBlock.(Air); !ok {
					info.flags = explosionBlockStopsRay
				}
				blockCache[current] = info
			}
			if info.flags&explosionBlockStopsRay != 0 {
				// Completely stop the ray if the current block is not air and unbreakable.
				break
			}

			pos = pos.Add(ray)
			// Air offers no resistance to the ray, only blocks and liquids reduce its force beyond the step decay.
			if info.flags&explosionBlockResists != 0 {
				blastForce -= explosionForceLost(info.resistance)
			}
			if blastForce > 0 && info.flags&explosionBlockAffected == 0 {
				info.flags |= explosionBlockAffected
				blockCache[current] = info
				affectedBlocks = append(affectedBlocks, current)
			}
		}
	}

	ctx := tx.Event()
	spawnFire := c.SpawnFire
	itemDropChance := c.ItemDropChance
	if tx.World().Handler().HandleExplosion(ctx, src, &affectedEntities, &affectedBlocks, &itemDropChance, &spawnFire); ctx.Cancelled() {
		return
	}

	for _, e := range affectedEntities {
		explodable, ok := e.(ExplodableEntity)
		if !ok {
			continue
		}
		impact := c.Impact(tx, explosionPos, size, e.Position(), e.H().Type().BBox(e).Translate(e.Position()))
		if c.SuppressUnderwaterImpact && impact <= 0 {
			// The blast never reached the entity. Skip the call entirely, as entities with a constant damage term,
			// such as players, would otherwise still be hurt through the liquid that blocked it.
			continue
		}
		explodable.Explode(src, impact)
	}

	blast := make(map[cube.Pos]struct{}, len(affectedBlocks))
	for _, pos := range affectedBlocks {
		blast[pos] = struct{}{}
	}
	for _, pos := range affectedBlocks {
		bl := tx.Block(pos)
		if explodable, ok := bl.(Explodable); ok {
			explodable.Explode(src, pos, tx)
		} else if breakable, ok := bl.(Breakable); ok {
			// Clear the block first so break handlers see the post-break world, this is required by things such as redstone updates.
			tx.SetBlock(pos, nil, nil)
			breakHandler := breakable.BreakInfo().BreakHandler
			if breakHandler != nil {
				breakHandler(pos, tx, nil)
			}
			if itemDropChance > r.Float64() {
				for _, drop := range breakable.BreakInfo().Drops(item.ToolNone{}, nil) {
					dropItem(tx, drop, pos.Vec3Centre())
				}
			}
			removeDependents(pos, tx, blast)
		}
	}

	if spawnFire {
		for _, pos := range affectedBlocks {
			if r.IntN(3) == 0 {
				if _, ok := tx.Block(pos).(Air); ok && tx.Block(pos.Side(cube.FaceDown)).Model().FaceSolid(pos, cube.FaceUp, tx) {
					Fire{}.Start(tx, pos)
				}
			}
		}
	}

	tx.AddParticle(explosionPos, c.Particle)
	tx.PlaySound(explosionPos, c.Sound)
}

// explosionForceLost is the blast force a ray loses on each step through a block with the blast resistance passed.
func explosionForceLost(resistance float64) float64 {
	return (resistance + 0.3) * explosionRayStep
}

// ExplosionCanBreak reports whether a ray of an explosion of the size passed can break the block at pos in src, however
// close it is. Like in Explode, the liquid in a waterlogged block shields it, which only counts if src is a
// world.LiquidSource. A block it can't break may still go with one that supports it, such as the other half of a door.
func ExplosionCanBreak(src world.BlockSource, pos cube.Pos, size float64) bool {
	breakable, ok := src.Block(pos).(Breakable)
	if !ok {
		return false
	}
	resistance := breakable.BreakInfo().BlastResistance
	if liquids, ok := src.(world.LiquidSource); ok {
		if l, ok := liquids.Liquid(pos); ok {
			resistance = l.BlastResistance()
		}
	}
	return size*explosionMaxForce > explosionForceLost(resistance)
}

// ExplosionImpactUpperBound returns the impact with full exposure. The result
// bounds Impact without reading any blocks, making it useful before expensive
// exposure checks.
func ExplosionImpactUpperBound(origin mgl64.Vec3, size float64, entityPos mgl64.Vec3) float64 {
	if size <= 0 {
		return 0
	}
	return max(0, 1-entityPos.Sub(origin).Len()/(size*2))
}

// Impact returns the distance- and exposure-adjusted impact of an explosion on
// an entity box. It uses the same calculation as Explode before entity damage
// and armour are applied.
func (c ExplosionConfig) Impact(src world.BlockSource, origin mgl64.Vec3, size float64, entityPos mgl64.Vec3, box cube.BBox) float64 {
	bound := ExplosionImpactUpperBound(origin, size, entityPos)
	if bound == 0 {
		return 0
	}
	return bound * c.Exposure(src, origin, box)
}

// Reaches reports whether an explosion has any impact on an entity box: whether
// Impact is above 0. It stops at the first ray that gets through, so it costs
// far less than Impact for a box in the open.
func (c ExplosionConfig) Reaches(src world.BlockSource, origin mgl64.Vec3, size float64, entityPos mgl64.Vec3, box cube.BBox) bool {
	return ExplosionImpactUpperBound(origin, size, entityPos) > 0 && c.exposure(src, origin, box, true) > 0
}

// ExplosionDamage returns the raw player damage for an explosion impact, before
// armour, enchantments, and effects reduce it.
func ExplosionDamage(size, impact float64) float64 {
	return math.Floor((impact*impact+impact)*3.5*size*2 + 1)
}

// Exposure returns the fraction of rays from origin to box that reach it without hitting a
// block in src. SuppressUnderwaterImpact only applies if src is a world.LiquidSource.
func (c ExplosionConfig) Exposure(src world.BlockSource, origin mgl64.Vec3, box cube.BBox) float64 {
	return c.exposure(src, origin, box, false)
}

// exposure returns Exposure or, with anyRay set, 1 as soon as one ray reaches box.
func (c ExplosionConfig) exposure(src world.BlockSource, origin mgl64.Vec3, box cube.BBox, anyRay bool) float64 {
	boxMin, boxMax := box.Min(), box.Max()
	diff := boxMax.Sub(boxMin).Mul(2.0).Add(mgl64.Vec3{1, 1, 1})
	if diff[0] <= 0 || diff[1] <= 0 || diff[2] <= 0 {
		return 0.0
	}

	step := mgl64.Vec3{1.0 / diff[0], 1.0 / diff[1], 1.0 / diff[2]}
	if step[0] < 0.0 || step[1] < 0.0 || step[2] < 0.0 {
		return 0.0
	}

	xOffset := (1.0 - math.Floor(diff[0])/diff[0]) / 2.0
	zOffset := (1.0 - math.Floor(diff[2])/diff[2]) / 2.0

	liquids, underwater := src.(world.LiquidSource)
	underwater = underwater && c.SuppressUnderwaterImpact

	// The rays share an origin, so they cross the same few blocks over and over.
	var cells [64]struct {
		pos    cube.Pos
		block  world.Block
		liquid bool
	}
	// A block that stops one ray likely stops others, which then need no trace. Each box is just inside its block, so
	// that a trace of any ray through it is certain to visit the block.
	var covers [4]cube.BBox
	var covered int
	var checks, misses float64
	for x := 0.0; x <= 1.0; x += step[0] {
		for z := 0.0; z <= 1.0; z += step[2] {
			for y := 0.0; y <= 1.0; y += step[1] {
				if anyRay && misses > 0 {
					return 1
				}
				point := mgl64.Vec3{
					lerp(x, boxMin[0], boxMax[0]) + xOffset,
					lerp(y, boxMin[1], boxMax[1]),
					lerp(z, boxMin[2], boxMax[2]) + zOffset,
				}
				checks++
				if mgl64.FloatEqual(point.Sub(origin).LenSqr(), 0) {
					// Nothing can block a ray of no length, and TraverseBlocks panics on one.
					misses++
					continue
				}

				if slices.ContainsFunc(covers[:min(covered, len(covers))], func(cover cube.BBox) bool {
					return trace.BBoxIntersects(cover, origin, point)
				}) {
					continue
				}

				var collided bool
				trace.TraverseBlocks(origin, point, func(pos cube.Pos) (cont bool) {
					cell := &cells[pos[0]&3|pos[1]&3<<2|pos[2]&3<<4]
					if cell.block == nil && !cell.liquid || cell.pos != pos {
						cell.pos = pos
						if underwater {
							_, cell.liquid = liquids.Liquid(pos)
						}
						if !cell.liquid {
							cell.block = src.Block(pos)
						}
					}
					collided = cell.liquid || trace.BlockIntersects(pos, src, cell.block, origin, point)
					if collided && (cell.liquid || isFull(cell.block)) {
						covers[covered%len(covers)] = cube.Box(0, 0, 0, 1, 1, 1).Grow(-1e-6).Translate(pos.Vec3())
						covered++
					}
					return !collided
				})

				if !collided {
					misses++
				}
			}
		}
	}
	if checks == 0 {
		return 0.0
	}
	return misses / checks
}

// isFull reports whether b fills its whole cell.
func isFull(b world.Block) bool {
	_, full := b.Model().(model.Solid)
	return full
}

// lerp returns the linear interpolation between a and b at t.
func lerp(a, b, t float64) float64 {
	return b + a*(t-b)
}

// removeDependents removes the blocks in the blast of an explosion that depended on the block at the position passed.
// Neighbour updates only run at the end of a tick, so the other half of a block such as a door or a bed would still be
// standing when the explosion reaches it and would drop a second item of its own.
func removeDependents(pos cube.Pos, tx *world.Tx, blast map[cube.Pos]struct{}) {
	pos.Neighbours(func(neighbour cube.Pos) {
		if _, ok := blast[neighbour]; !ok {
			// Blocks outside the blast are removed by the neighbour updates at the end of the tick, which drop no
			// items of their own.
			return
		}
		if ticker, ok := tx.Block(neighbour).(world.NeighbourUpdateTicker); ok {
			ticker.NeighbourUpdateTick(neighbour, pos, tx)
		}
	}, tx.Range())
}
