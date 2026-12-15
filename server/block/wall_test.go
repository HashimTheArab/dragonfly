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
		if !ok || len(shape) == 0 {
			t.Fatalf("missing vanilla collision for %+v", wall)
		}
		boxes := wall.Model().BBox(cube.Pos{}, nil)
		if len(boxes) == 0 {
			t.Fatalf("missing wall collision for %+v", wall)
		}
		low, high := boxes[0].Min(), boxes[0].Max()
		for _, box := range boxes {
			if got, want := box.Max().Y(), float64(shape[0][4]); got != want {
				t.Fatalf("%+v collision height = %v, want %v", wall, got, want)
			}
			for axis := range low {
				low[axis], high[axis] = min(low[axis], box.Min()[axis]), max(high[axis], box.Max()[axis])
			}
		}
		for axis := range low {
			if low[axis] != float64(shape[0][axis]) || high[axis] != float64(shape[0][axis+3]) {
				t.Fatalf("%+v collision bounds = %v to %v, want %v", wall, low, high, shape[0])
			}
		}
	}
}
