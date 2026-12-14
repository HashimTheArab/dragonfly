package entity

import (
	"testing"

	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/block/cube/trace"
	"github.com/go-gl/mathgl/mgl64"
)

func TestPredictProjectileLanding_Obstacles(t *testing.T) {
	floor := pearlPredictionBlocks{}
	for z := 0; z <= 16; z++ {
		floor[cube.Pos{0, 0, z}] = block.Stone{}
	}
	for _, tt := range []struct {
		name      string
		blocks    pearlPredictionBlocks
		velocity  mgl64.Vec3
		gravity   float64
		obstacles []cube.BBox
		start     mgl64.Vec3
		obstacle  bool
		unknown   func(cube.Pos) bool
		miss      bool
		want      mgl64.Vec3
	}{
		{name: "obstacle in the path", blocks: pearlPredictionBlocks{{0, 1, 6}: block.Stone{}}, velocity: mgl64.Vec3{0, 0, 1}, obstacles: []cube.BBox{cube.Box(0, 1, 2.25, 1, 2, 3)}, obstacle: true, want: mgl64.Vec3{0.5, 1.5, 2.25}},
		{name: "block before the obstacle", blocks: pearlPredictionBlocks{{0, 1, 3}: block.Stone{}}, velocity: mgl64.Vec3{0, 0, 1}, obstacles: []cube.BBox{cube.Box(0, 1, 4, 1, 2, 5)}, want: mgl64.Vec3{0.5, 1.5, 3}},
		{name: "obstacle before a block within one tick", blocks: pearlPredictionBlocks{{0, 1, 4}: block.Stone{}}, velocity: mgl64.Vec3{0, 0, 4}, obstacles: []cube.BBox{cube.Box(0, 1, 2.5, 1, 2, 3)}, obstacle: true, want: mgl64.Vec3{0.5, 1.5, 2.5}},
		{name: "nearer of two obstacles", blocks: pearlPredictionBlocks{}, velocity: mgl64.Vec3{0, 0, 4}, obstacles: []cube.BBox{cube.Box(0, 1, 3, 1, 2, 3.5), cube.Box(0, 1, 2, 1, 2, 2.5)}, obstacle: true, want: mgl64.Vec3{0.5, 1.5, 2}},
		{name: "obstacle before unknown terrain within one tick", blocks: pearlPredictionBlocks{}, velocity: mgl64.Vec3{0, 0, 4}, obstacles: []cube.BBox{cube.Box(0, 1, 2.5, 1, 2, 3)}, unknown: func(pos cube.Pos) bool { return pos[2] >= 4 }, obstacle: true, want: mgl64.Vec3{0.5, 1.5, 2.5}},
		{name: "obstacle inside unknown terrain", blocks: pearlPredictionBlocks{}, velocity: mgl64.Vec3{0, 0, 4}, obstacles: []cube.BBox{cube.Box(0, 1, 4.25, 1, 2, 5)}, unknown: func(pos cube.Pos) bool { return pos[2] >= 4 }, miss: true, want: mgl64.Vec3{0.5, 1.5, 0.5}},
		{name: "obstacle flush with unknown terrain", blocks: pearlPredictionBlocks{}, velocity: mgl64.Vec3{0, 0, 4}, obstacles: []cube.BBox{cube.Box(0, 1, 4, 1, 2, 5)}, unknown: func(pos cube.Pos) bool { return pos[2] >= 4 }, miss: true, want: mgl64.Vec3{0.5, 1.5, 0.5}},
		{name: "obstacle inside unknown terrain entered at a corner", blocks: pearlPredictionBlocks{}, start: mgl64.Vec3{-0.9375, 1.5, -0.9375}, velocity: mgl64.Vec3{2.75, 0, 2.75}, obstacles: []cube.BBox{cube.Box(0.375, 1, 0.375, 1.375, 2, 1.375)}, unknown: func(pos cube.Pos) bool { return pos[0] >= 0 && pos[2] >= 0 }, miss: true, want: mgl64.Vec3{-0.9375, 1.5, -0.9375}},
		{name: "arc over an obstacle below its chord", blocks: floor, velocity: mgl64.Vec3{0, 1, 1}, gravity: 0.25, obstacles: []cube.BBox{cube.Box(0, 1, 4, 1, 2.5, 5)}, want: mgl64.Vec3{0.5, 1, 9.9}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			available := func(pos cube.Pos) bool { return tt.unknown == nil || !tt.unknown(pos) }
			start := tt.start
			if start == (mgl64.Vec3{}) {
				start = mgl64.Vec3{0.5, 1.5, 0.5}
			}
			got, ok := PredictProjectileLanding(tt.blocks, available, start, tt.velocity, ProjectilePhysics{Gravity: tt.gravity}, 40, tt.obstacles...)
			if ok == tt.miss || got.Hit == tt.miss || got.Obstacle != tt.obstacle || got.Position.Sub(tt.want).Len() > 1e-6 {
				t.Fatalf("impact = %+v, %t; want obstacle %t at %v", got, ok, tt.obstacle, tt.want)
			}
		})
	}
}

func TestPredictProjectileLanding_BlockHitAllocations(t *testing.T) {
	wall := cube.Pos{0, 1, 3}
	blocks := pearlPredictionBlocks{wall: block.Stone{}}
	available := func(cube.Pos) bool { return true }
	start, end := mgl64.Vec3{0.5, 1.5, 0.5}, mgl64.Vec3{0.5, 1.5, 4}
	intercept := testing.AllocsPerRun(100, func() {
		trace.BlockIntercept(wall, blocks, blocks.Block(wall), start, end)
	})
	for _, obstacles := range [][]cube.BBox{nil, {cube.Box(5, 1, 0, 6, 2, 1)}} {
		got := testing.AllocsPerRun(100, func() {
			PredictProjectileLanding(blocks, available, start, mgl64.Vec3{0, 0, 1}, ProjectilePhysics{}, 40, obstacles...)
		})
		if got != intercept {
			t.Fatalf("%d obstacles: prediction allocates %v times, the block intercept %v", len(obstacles), got, intercept)
		}
	}
}
