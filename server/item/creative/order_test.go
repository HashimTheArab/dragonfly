package creative

import (
	"slices"
	"testing"
)

func TestVanillaItemIndex_IncludesUnregisteredItems(t *testing.T) {
	trident, ok := VanillaItemIndex("minecraft:trident")
	bread, found := VanillaItemIndex("minecraft:bread")
	if !ok || !found || trident >= bread {
		t.Fatalf("expected trident (%d, %t) before bread (%d, %t)", trident, ok, bread, found)
	}
	if _, ok := VanillaItemIndex("addon:token"); ok {
		t.Fatal("custom item appeared in the vanilla catalog")
	}
}

func TestVanillaItemIndex_ReturnsFirstPosition(t *testing.T) {
	const name = "minecraft:enchanted_book"
	items := readVanillaCatalog().Items
	index, ok := VanillaItemIndex(name)
	if !ok || items[index].Name != name {
		t.Fatalf("index = %d, %t", index, ok)
	}
	named := func(entry creativeItemEntry) bool { return entry.Name == name }
	if slices.ContainsFunc(items[:index], named) || !slices.ContainsFunc(items[index+1:], named) {
		t.Fatalf("index %d is not the first of several positions", index)
	}
}
