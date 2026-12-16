package entity

import (
	"testing"

	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
)

type geometryBlockSource map[cube.Pos]world.Block

// Block supplies explicit geometry and air for every other queried cell.
func (s geometryBlockSource) Block(pos cube.Pos) world.Block {
	if b, ok := s[pos]; ok {
		return b
	}
	return block.Air{}
}

func TestBlockBBoxesAround_PreservesFarPartialGeometry(t *testing.T) {
	const x = 8388609
	src := geometryBlockSource{cube.Pos{x, 63, 0}: block.Lantern{}}
	boxes := BlockBBoxesAround(src, cube.Box(x+.4, 63.45, .4, x+.6, 63.55, .6))
	want := cube.Box(x+.3125, 63, .3125, x+.6875, 63.5, .6875)
	if len(boxes) != 1 || boxes[0] != want {
		t.Fatalf("partial collision boxes = %v, want %v", boxes, want)
	}
}

func TestMovementComputer_WallCollision(t *testing.T) {
	w := world.Config{}.New()
	t.Cleanup(func() { _ = w.Close() })
	mustDo(t, w, func(tx *world.Tx) {
		tx.SetBlock(cube.Pos{0, 10, 0}, block.Wall{Block: block.Cobblestone{}, Post: true}, nil)
		tx.SetBlock(cube.Pos{4, 10, 0}, block.Wall{Block: block.Cobblestone{}, NorthConnection: block.ShortWallConnection(), EastConnection: block.ShortWallConnection()}, nil)
		for _, tt := range []struct {
			name           string
			pos, vel, want mgl64.Vec3
			gravity        float64
			onGround       bool
		}{
			{name: "item dropped on top", pos: mgl64.Vec3{.5, 12, .5}, gravity: .04, want: mgl64.Vec3{.5, 11.5, .5}, onGround: true},
			{name: "item dropped on the corner between two arms", pos: mgl64.Vec3{4.9, 12, .1}, gravity: .04, want: mgl64.Vec3{4.9, 11.5, .1}, onGround: true},
			{name: "item moving into the side above the outline", pos: mgl64.Vec3{-.25, 11.3, .5}, vel: mgl64.Vec3{.5}, want: mgl64.Vec3{.125, 11.3, .5}},
		} {
			e := tx.AddEntity(NewItem(world.EntitySpawnOpts{Position: tt.pos}, item.NewStack(block.Stone{}, 1)))
			c, pos, vel := &MovementComputer{Gravity: tt.gravity, Drag: .02}, tt.pos, tt.vel
			for range 40 {
				m := c.TickMovement(e, pos, vel, cube.Rotation{}, tx)
				pos, vel = m.Position(), m.Velocity()
			}
			if !pos.ApproxEqualThreshold(tt.want, 1e-6) || c.OnGround() != tt.onGround {
				t.Errorf("%s: position = %v, on ground = %t, want %v, %t", tt.name, pos, c.OnGround(), tt.want, tt.onGround)
			}
		}
	})
}
