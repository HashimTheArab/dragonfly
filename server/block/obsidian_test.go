package block

import (
	"testing"

	"github.com/df-mc/dragonfly/server/world"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

// Geyser's obsidian is obsidian in the palettes that advertise it, and still encodes as Geyser's own block.
func TestObsidian_GeyserNetworkPalette(t *testing.T) {
	plain, err := world.NewNetworkBlockRegistry(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := plain.StateToRuntimeID("geyser_custom:obsidian", nil); ok {
		t.Fatal("palette holds Geyser's obsidian without advertising it")
	}

	geyser, err := world.NewNetworkBlockRegistry([]protocol.BlockEntry{
		{Name: "geyser_custom:obsidian"}, {Name: "geyser_custom:crying_obsidian"},
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := world.MarshalBlockRegistry(geyser)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := world.UnmarshalBlockRegistry(data)
	if err != nil {
		t.Fatal(err)
	}
	for name, registry := range map[string]world.BlockRegistry{"network": geyser, "snapshot": restored} {
		for state, want := range map[string]Obsidian{
			"minecraft:obsidian":            {},
			"minecraft:crying_obsidian":     {Crying: true},
			"geyser_custom:obsidian":        {Geyser: true},
			"geyser_custom:crying_obsidian": {Geyser: true, Crying: true},
		} {
			rid, ok := registry.StateToRuntimeID(state, nil)
			if !ok {
				t.Fatalf("%s: %s missing", name, state)
			}
			b, _ := registry.BlockByRuntimeID(rid)
			if b != want {
				t.Errorf("%s: %s decoded as %#v, want %#v", name, state, b, want)
			}
			if got := registry.BlockRuntimeID(want); got != rid {
				t.Errorf("%s: %s encoded as runtime ID %d, want %d", name, state, got, rid)
			}
		}
	}
}
