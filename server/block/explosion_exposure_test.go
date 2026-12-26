package block

import (
	"math/rand/v2"
	"testing"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/block/model"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
)

// blockSource is a world of only the blocks it is given.
type blockSource map[cube.Pos]world.Block

func (s blockSource) Block(pos cube.Pos) world.Block {
	if b, ok := s[pos]; ok {
		return b
	}
	return Air{}
}

func TestExposure(t *testing.T) {
	box := cube.Box(0, 0, 0, 1, 1, 1).Translate(mgl64.Vec3{10, 0, 0})
	origin := mgl64.Vec3{0, 0.5, 0.5}

	if got := (ExplosionConfig{}).Exposure(blockSource{}, origin, box); got != 1 {
		t.Fatalf("open line of sight = %v, want 1", got)
	}

	// A wall of stone across the path stops every ray.
	walled := blockSource{}
	for y := -1; y <= 2; y++ {
		for z := -1; z <= 2; z++ {
			walled[cube.Pos{5, y, z}] = Stone{}
		}
	}
	if got := (ExplosionConfig{}).Exposure(walled, origin, box); got != 0 {
		t.Fatalf("fully walled off = %v, want 0", got)
	}

	// A degenerate box has nothing to sample.
	degenerate := cube.Box(0, 0, 0, 0, 0, 0)
	if got := (ExplosionConfig{}).Exposure(blockSource{}, mgl64.Vec3{}, degenerate); got != 1 {
		t.Fatalf("point box at the origin = %v, want 1 (nothing can occlude it)", got)
	}
}

// countingSource counts how often each block of open air is read.
type countingSource map[cube.Pos]int

func (s countingSource) Block(pos cube.Pos) world.Block {
	s[pos]++
	return Air{}
}

func TestExposure_ReadsNearbyBlocksOnce(t *testing.T) {
	src := countingSource{}
	(ExplosionConfig{}).Exposure(src, mgl64.Vec3{.5, .5, .5}, cube.Box(2.2, 0, .2, 2.8, 1.8, .8))
	for pos, reads := range src {
		if reads != 1 {
			t.Errorf("block %v was read %d times, want once", pos, reads)
		}
	}
}

func TestExplosionImpact(t *testing.T) {
	origin := mgl64.Vec3{0, .5, .5}
	entityPos := mgl64.Vec3{2, .5, .5}
	box := cube.Box(1.7, 0, .2, 2.3, 1.8, .8)
	cfg := ExplosionConfig{}
	if got := ExplosionImpactUpperBound(origin, 5, entityPos); got != .8 {
		t.Fatalf("upper bound = %v, want .8", got)
	}
	if got := cfg.Impact(blockSource{}, origin, 5, entityPos, box); got != .8 {
		t.Fatalf("open impact = %v, want .8", got)
	}
	walled := blockSource{}
	for y := -1; y <= 2; y++ {
		for z := -1; z <= 2; z++ {
			walled[cube.Pos{1, y, z}] = Stone{}
		}
	}
	if got := cfg.Impact(walled, origin, 5, entityPos, box); got != 0 {
		t.Fatalf("walled impact = %v, want 0", got)
	}
	if got := cfg.Impact(blockSource{}, origin, 5, mgl64.Vec3{11, .5, .5}, box); got != 0 {
		t.Fatalf("out-of-range impact = %v, want 0", got)
	}
	if got := ExplosionDamage(5, .8); got != 51 {
		t.Fatalf("raw damage = %v, want 51", got)
	}
}

// liquidSource adds liquids to blockSource.
type liquidSource struct {
	blockSource
	liquids map[cube.Pos]world.Liquid
}

func (s liquidSource) Liquid(pos cube.Pos) (world.Liquid, bool) {
	l, ok := s.liquids[pos]
	return l, ok
}

// Underwater suppression needs a source that knows about liquids.
func TestExposure_UnderwaterSuppressionNeedsALiquidSource(t *testing.T) {
	box := cube.Box(0, 0, 0, 1, 1, 1).Translate(mgl64.Vec3{10, 0, 0})
	origin := mgl64.Vec3{0, 0.5, 0.5}
	cfg := ExplosionConfig{SuppressUnderwaterImpact: true}

	water := map[cube.Pos]world.Liquid{}
	for y := -1; y <= 2; y++ {
		for z := -1; z <= 2; z++ {
			water[cube.Pos{5, y, z}] = Water{Depth: 8}
		}
	}
	if got := cfg.Exposure(liquidSource{blockSource{}, water}, origin, box); got != 0 {
		t.Fatalf("water wall with a LiquidSource = %v, want 0", got)
	}
	// The same wall, but the source cannot see liquids.
	if got := cfg.Exposure(blockSource{}, origin, box); got != 1 {
		t.Fatalf("block-only source = %v, want 1", got)
	}
}

// TestExplosionReaches checks that Reaches agrees with Impact in cluttered
// terrain, where many boxes are reached by a few rays or by none.
func TestExplosionReaches(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	cfg, origin := ExplosionConfig{SuppressUnderwaterImpact: true}, mgl64.Vec3{.5, .5, .5}
	outcomes := map[bool]int{}
	for range 5000 {
		src := liquidSource{blockSource{}, map[cube.Pos]world.Liquid{}}
		for range 350 {
			pos := cube.Pos{r.IntN(14) - 7, r.IntN(6) - 2, r.IntN(14) - 7}
			switch r.IntN(6) {
			case 0:
				src.liquids[pos] = Water{Depth: 8}
			case 1:
				src.blockSource[pos] = WoodFence{}
			default:
				src.blockSource[pos] = Stone{}
			}
		}
		pos := mgl64.Vec3{r.Float64()*20 - 10, r.Float64()*3 - 1, r.Float64()*20 - 10}
		box := cube.Box(-.3, 0, -.3, .3, 1.8, .3)
		if r.IntN(2) == 0 {
			box = cube.Box(-1, 0, -1, 1, 2, 1)
		}
		box = box.Translate(pos)
		want := cfg.Impact(src, origin, 5, pos, box) > 0
		if got := cfg.Reaches(src, origin, 5, pos, box); got != want {
			t.Fatalf("reaches %v = %t, want %t", box, got, want)
		}
		outcomes[want]++
	}
	if outcomes[true] < 500 || outcomes[false] < 500 {
		t.Fatalf("the scenes reach %d boxes and miss %d, want many of both", outcomes[true], outcomes[false])
	}
}

// TestExplosionReaches_OriginOnSample checks a box with a sample a rounding
// error away from the origin, where the ray has next to no length.
func TestExplosionReaches_OriginOnSample(t *testing.T) {
	origin, pos := mgl64.Vec3{.2, 64, .5}, mgl64.Vec3{1.2, 64, 1.5}
	box := cube.Box(-1, 0, -1, 1, 2, 1).Translate(pos)
	if !(ExplosionConfig{}).Reaches(blockSource{}, origin, 6, pos, box) {
		t.Fatal("the explosion does not reach a box it touches")
	}
}

// TestExplosionReaches_StopsAtFirstClearRay checks that a box in the open reads
// fewer blocks than its whole exposure.
func TestExplosionReaches_StopsAtFirstClearRay(t *testing.T) {
	origin, pos := mgl64.Vec3{.5, .5, .5}, mgl64.Vec3{4.5, .5, .5}
	box := cube.Box(-.3, 0, -.3, .3, 1.8, .3).Translate(pos)
	reaches, exposure := countingSource{}, countingSource{}
	ExplosionConfig{}.Reaches(reaches, origin, 6, pos, box)
	ExplosionConfig{}.Exposure(exposure, origin, box)
	if len(reaches) == 0 || len(reaches) >= len(exposure) {
		t.Fatalf("Reaches read %d blocks, want fewer than the %d of Exposure", len(reaches), len(exposure))
	}
}

// tracedStone is stone whose model Exposure does not know to be full, so every ray to it is traced.
type tracedStone struct{ Stone }

type tracedModel struct{ model.Solid }

func (tracedStone) Model() world.BlockModel { return tracedModel{} }

// TestExposure_CoverMatchesTracingEveryRay checks that skipping the trace of a ray behind a block that stopped another
// changes no exposure.
func TestExposure_CoverMatchesTracingEveryRay(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	partial := 0
	for range 5000 {
		quick, traced := blockSource{}, blockSource{}
		for range 250 {
			pos := cube.Pos{r.IntN(14) - 7, r.IntN(6) - 2, r.IntN(14) - 7}
			quick[pos], traced[pos] = Stone{}, tracedStone{}
		}
		origin := mgl64.Vec3{float64(r.IntN(3)) / 2, float64(r.IntN(3)) / 2, float64(r.IntN(3)) / 2}
		box := cube.Box(-.3, 0, -.3, .3, 1.8, .3).Translate(mgl64.Vec3{r.Float64()*14 - 7, float64(r.IntN(3) - 1), r.Float64()*14 - 7})
		want := ExplosionConfig{}.Exposure(traced, origin, box)
		if got := (ExplosionConfig{}).Exposure(quick, origin, box); got != want {
			t.Fatalf("exposure of %v from %v = %v, want %v", box, origin, got, want)
		}
		if want > 0 && want < 1 {
			partial++
		}
	}
	if partial < 500 {
		t.Fatalf("only %d boxes are partly covered, want many", partial)
	}
}

// BenchmarkExplosionReaches measures a player in the open and one behind a wall, where no ray gets through.
func BenchmarkExplosionReaches(b *testing.B) {
	origin, pos := mgl64.Vec3{.5, 1, .5}, mgl64.Vec3{4.5, 1, .5}
	box := cube.Box(-.3, 0, -.3, .3, 1.8, .3).Translate(pos)
	walled := blockSource{}
	for y := 0; y <= 4; y++ {
		for z := -2; z <= 2; z++ {
			walled[cube.Pos{3, y, z}] = Obsidian{}
		}
	}
	for name, src := range map[string]blockSource{"open": {}, "covered": walled} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				ExplosionConfig{}.Reaches(src, origin, 6, pos, box)
			}
		})
	}
}

func TestExplosionCanBreak(t *testing.T) {
	pos := cube.Pos{1, 2, 3}
	for _, test := range []struct {
		name  string
		block world.Block
		water bool
		size  float64
		want  bool
	}{
		{"glass", Glass{}, false, 6, true},
		{"stone", Stone{}, false, 6, true},
		{"waterlogged slab", Slab{Block: Stone{}}, true, 6, false},
		{"obsidian", Obsidian{}, false, 6, false},
		{"bedrock", Bedrock{}, false, 6, false},
		{"air", Air{}, false, 6, false},
		{"open water in a huge blast", Water{Depth: 8}, true, 24, false},
	} {
		src := liquidSource{blockSource{pos: test.block}, map[cube.Pos]world.Liquid{}}
		if test.water {
			src.liquids[pos] = Water{Depth: 8}
		}
		if got := ExplosionCanBreak(src, pos, test.size); got != test.want {
			t.Errorf("%s = %t, want %t", test.name, got, test.want)
		}
	}
}
