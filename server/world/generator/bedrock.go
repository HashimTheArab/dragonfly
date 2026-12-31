package generator

import (
	"math"

	"github.com/df-mc/dragonfly/server/world"
)

// NearestRuinedPortal returns the X and Z of the nearest ruined portal start within 1024
// blocks of x and z horizontally. The placement rule was verified against Bedrock Dedicated
// Server 1.26.70.3 and applies to vanilla generation in the Overworld and Nether. The origin
// may be fractional and must lie within the signed 32-bit Bedrock block coordinate range. The
// result identifies the start chunk centre.
func NearestRuinedPortal(seed int64, dimension world.Dimension, x, z float64) (portalX, portalZ int, found bool) {
	const maxDistance = 1024
	if !(x >= math.MinInt32 && x < math.MaxInt32+1 && z >= math.MinInt32 && z < math.MaxInt32+1) {
		return 0, 0, false
	}
	var spacing, spread int64
	switch dimension {
	case world.Overworld:
		spacing, spread = 40, 25
	case world.Nether:
		spacing, spread = 25, 15
	default:
		return 0, 0, false
	}
	period := spacing * 16
	regionX, regionZ := floorDiv(int64(math.Floor(x)), period), floorDiv(int64(math.Floor(z)), period)
	best := float64(maxDistance * maxDistance)
	for ring := int64(0); ring <= (maxDistance+period-1)/period; ring++ {
		for rx := regionX - ring; rx <= regionX+ring; rx++ {
			for rz := regionZ - ring; rz <= regionZ+ring; rz++ {
				if rx != regionX-ring && rx != regionX+ring && rz != regionZ-ring && rz != regionZ+ring {
					continue
				}
				xr, zr := ruinedPortalStart(uint32(seed), rx, rz, spacing, spread)
				if xr < math.MinInt32 || xr > math.MaxInt32 || zr < math.MinInt32 || zr > math.MaxInt32 {
					continue
				}
				dx, dz := float64(xr)-x, float64(zr)-z
				distance := dx*dx + dz*dz
				if distance <= best && (!found || distance < best) {
					portalX, portalZ, best, found = int(xr), int(zr), distance, true
				}
			}
		}
	}
	return
}

func ruinedPortalStart(seed uint32, regionX, regionZ, spacing, spread int64) (x, z int64) {
	const (
		xMultiplier = 341873128712
		zMultiplier = 132897987541
		salt        = 40552231
	)
	regionSeed := seed + uint32(regionX*xMultiplier+regionZ*zMultiplier+salt)
	first, second := firstMT19937(regionSeed)
	return 16*(regionX*spacing+int64(first%uint32(spread))) + 8,
		16*(regionZ*spacing+int64(second%uint32(spread))) + 8
}

func floorDiv(n, d int64) int64 {
	if n < 0 {
		return (n+1)/d - 1
	}
	return n / d
}

// IsSlimeChunk reports whether the chunk passes Bedrock's seed-independent slime-chunk check.
// Spawning also depends on biome and height.
func IsSlimeChunk(pos world.ChunkPos) bool {
	seed := uint32(pos[0])*0x1f1f1f1f ^ uint32(pos[1])
	first, _ := firstMT19937(seed)
	return first%10 == 0
}

// firstMT19937 returns the first two outputs without retaining a 624-word generator. These
// outputs use starting words 0, 1, 2, 397 and 398. Seed initialization fills them in order.
func firstMT19937(seed uint32) (first, second uint32) {
	word1 := mtSeedWord(seed, 1)
	word2 := mtSeedWord(word1, 2)
	word397 := word2
	for i := uint32(3); i <= 397; i++ {
		word397 = mtSeedWord(word397, i)
	}
	return mtOutput(seed, word1, word397), mtOutput(word1, word2, mtSeedWord(word397, 398))
}

func mtSeedWord(previous, index uint32) uint32 {
	return (previous^previous>>30)*1812433253 + index
}

func mtOutput(a, b, middle uint32) uint32 {
	mixed := a&0x80000000 | b&0x7fffffff
	value := middle ^ mixed>>1 ^ (mixed&1)*0x9908b0df
	value ^= value >> 11
	value ^= value << 7 & 0x9d2c5680
	value ^= value << 15 & 0xefc60000
	return value ^ value>>18
}
