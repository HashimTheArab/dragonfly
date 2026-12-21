package creative

import (
	"slices"
	"testing"

	"github.com/df-mc/dragonfly/server/world"
)

func TestVanillaItems(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	groups, items := VanillaItems()
	if len(groups) == 0 || len(items) == 0 {
		t.Fatalf("empty vanilla catalog: %d groups, %d items", len(groups), len(items))
	}
	categories := make(map[string]Category, len(groups))
	for _, group := range groups {
		categories[group.Name] = group.Category
	}
	for _, entry := range items {
		block, ok := entry.Stack.Item().(world.Block)
		if !ok {
			continue
		}
		name, _ := block.EncodeBlock()
		if name == "minecraft:diamond_ore" {
			if got := categories[entry.Group]; got != NatureCategory() {
				t.Fatalf("diamond ore category = %d, want nature", got.Uint8())
			}
			return
		}
	}
	t.Fatal("diamond ore missing from vanilla creative catalog")
}

func TestRegisterCreativeItems_LeavesOutInertPotions(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	groups, items := creativeGroups, creativeItemStacks
	t.Cleanup(func() { creativeGroups, creativeItemStacks = groups, items })
	registerCreativeItems()

	_, vanilla := VanillaItems()
	for _, test := range []struct {
		name       string
		meta       int16
		registered bool
	}{
		{"minecraft:potion", 0, true},
		{"minecraft:potion", 14, true},
		{"minecraft:arrow", 15, true},
		{"minecraft:potion", 43, false},
		{"minecraft:splash_potion", 44, false},
		{"minecraft:lingering_potion", 45, false},
		{"minecraft:arrow", 47, false},
		{"minecraft:potion", 48, false},
		{"minecraft:arrow", 49, false},
	} {
		has := func(entry Item) bool {
			name, meta := entry.Stack.Item().EncodeItem()
			return name == test.name && meta == test.meta
		}
		if !slices.ContainsFunc(vanilla, has) {
			t.Errorf("%s:%d missing from the vanilla catalog", test.name, test.meta)
		}
		if got := slices.ContainsFunc(creativeItemStacks, has); got != test.registered {
			t.Errorf("%s:%d in creative inventory = %v, want %v", test.name, test.meta, got, test.registered)
		}
	}
}
