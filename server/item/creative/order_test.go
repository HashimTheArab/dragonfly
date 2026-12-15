package creative

import "testing"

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
