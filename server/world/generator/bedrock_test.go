package generator

import (
	"testing"

	"github.com/df-mc/dragonfly/server/world"
)

func TestNearestRuinedPortal_Bedrock12670(t *testing.T) {
	// BDS 1.26.70.3: query /locate structure ruined_portal within each surrounding
	// region, then select the closest returned X/Z to the listed origin.
	tests := []struct {
		seed      int64
		dimension world.Dimension
		x, z      float64
		wantX     int
		wantZ     int
	}{
		{1234567890123456789, world.Overworld, -1, -1, 184, 232},
		{1234567890123456789, world.Overworld, -641, 640, -920, 712},
		{1234567890123456789, world.Overworld, 639, -640, 712, -376},
		{1234567890123456789, world.Overworld, 638, 638, 792, 984},
		{1234567890123456789, world.Nether, -1, -1, 104, 72},
		{1234567890123456789, world.Nether, -641, 640, -600, 472},
		{1234567890123456789, world.Nether, 639, -640, 456, -600},
		{1234567890123456789, world.Nether, 638, 638, 632, 904},
		{-867530998765432101, world.Overworld, -1, -1, 376, -280},
		{-867530998765432101, world.Overworld, -641, 640, -568, 280},
		{-867530998765432101, world.Overworld, 639, -640, 840, -904},
		{-867530998765432101, world.Overworld, 638, 638, 648, 776},
		{-867530998765432101, world.Nether, -1, -1, 24, 120},
		{-867530998765432101, world.Nether, -641, 640, -568, 600},
		{-867530998765432101, world.Nether, 639, -640, 520, -584},
		{-867530998765432101, world.Nether, 638, 638, 568, 456},
		{4294967297, world.Overworld, -1, -1, 56, 376},
		{4294967297, world.Overworld, -641, 640, -472, 728},
		{4294967297, world.Overworld, 639, -640, 680, -408},
		{4294967297, world.Overworld, 638, 638, 968, 760},
		{4294967297, world.Nether, -1, -1, 136, 136},
		{4294967297, world.Nether, -641, 640, -712, 472},
		{4294967297, world.Nether, 639, -640, 568, -744},
		{4294967297, world.Nether, 638, 638, 552, 856},
		{0, world.Overworld, 29_999_998, 0, 30_000_104, 248},
		{0, world.Overworld, 30_000_104, 248, 30_000_104, 248},
		{0, world.Nether, 0, 29_999_998, 232, 30_000_120},
		{1234567890123456789, world.Overworld, -149.25, -50.25, 184, 232},
		{1234567890123456789, world.Overworld, 100.875, -91.125, 184, 232},
	}
	for _, tc := range tests {
		x, z, ok := NearestRuinedPortal(tc.seed, tc.dimension, tc.x, tc.z)
		if !ok || x != tc.wantX || z != tc.wantZ {
			t.Errorf("seed %d, dimension %T, origin (%g, %g): got (%d, %d, %t), want (%d, %d)", tc.seed, tc.dimension, tc.x, tc.z, x, z, ok, tc.wantX, tc.wantZ)
		}
	}
}

func TestNearestRuinedPortal_NegativeRegionTie(t *testing.T) {
	// Both (-2984, 88) and (-2424, 152) are the same distance away.
	x, z, ok := NearestRuinedPortal(1234567890123456789, world.Overworld, -2704, 120)
	if !ok || x != -2984 || z != 88 {
		t.Fatalf("got (%d, %d, %t), want (-2984, 88)", x, z, ok)
	}
}

func TestIsSlimeChunk_SignedCoordinates(t *testing.T) {
	if !IsSlimeChunk(world.ChunkPos{-1, 0}) || IsSlimeChunk(world.ChunkPos{1, 0}) {
		t.Fatal("(-1, 0) qualifies as a slime chunk and (1, 0) does not")
	}
}
