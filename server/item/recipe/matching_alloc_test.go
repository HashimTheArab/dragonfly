package recipe_test

import (
	"testing"

	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/item/recipe"
)

func TestMatchingStacks_RejectsUnknownBeforeEncodingCarriedStack(t *testing.T) {
	type foreign struct{ recipe.Item }
	carried := item.NewStack(block.Planks{Wood: block.OakWood()}, 3)
	if allocs := testing.AllocsPerRun(100, func() {
		if match, ok := recipe.MatchingStacks(carried, foreign{}); match || ok {
			t.Fatal("accepted an unknown expected ingredient")
		}
		if match, ok := recipe.MatchingStacks(foreign{}, carried); match || ok {
			t.Fatal("accepted an unknown carried ingredient")
		}
	}); allocs != 0 {
		t.Fatalf("allocations per pair of rejected carried-stack comparisons = %v, want 0", allocs)
	}
}
