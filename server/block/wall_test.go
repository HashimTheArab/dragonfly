package block

import (
	"testing"

	sharedblock "github.com/cinnabar-mc/protocolgen/generated/data/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
)

func TestWall_Collision(t *testing.T) {
	reg := world.DefaultBlockRegistry
	reg.Finalize()
	for _, wall := range allWalls() {
		hash, _ := reg.RuntimeIDToHash(reg.BlockRuntimeID(wall))
		state, _ := sharedblock.StateByHash(hash)
		props, _ := sharedblock.PropertiesAt(state.Properties)
		shape, ok := sharedblock.Shape(props.CollisionShape)
		if !ok || len(shape) != 1 {
			t.Fatalf("vanilla collision for %+v = %v, want one box", wall, shape)
		}
		v := shape[0]
		want := cube.Box(float64(v[0]), float64(v[1]), float64(v[2]), float64(v[3]), float64(v[4]), float64(v[5]))
		if boxes := wall.Model().BBox(cube.Pos{}, nil); len(boxes) != 1 || boxes[0] != want {
			t.Fatalf("%+v collision = %v, want %v", wall, boxes, want)
		}
	}
}
