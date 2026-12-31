package block

import (
	"testing"

	"github.com/df-mc/dragonfly/server/world"
)

func TestVault_ResolvesEveryState(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	for _, state := range allVaults() {
		name, props := state.EncodeBlock()
		id, ok := world.DefaultBlockRegistry.StateToRuntimeID(name, props)
		if !ok {
			t.Fatalf("missing state %v", props)
		}
		if mapped := world.BlockRuntimeID(state); mapped != id {
			t.Fatalf("state %v encoded to %d, want %d", props, mapped, id)
		}
		emission, dampening := world.VanillaBlockLight(name, props)
		if got := world.DefaultBlockRegistry.LightBlock(id); got != emission {
			t.Fatalf("state %v emits %d, want %d", props, got, emission)
		}
		if got := world.DefaultBlockRegistry.FilteringBlock(id); got != dampening {
			t.Fatalf("state %v filters %d, want %d", props, got, dampening)
		}
		resolved, _ := world.BlockByRuntimeID(id)
		if v, ok := resolved.(Vault); !ok || v.State != state.(Vault).State || v.Key() != state.(Vault).Key() {
			t.Fatalf("state %v decoded as %#v", props, resolved)
		}
	}
}
