package recipe_test

import (
	"testing"

	_ "github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/item/recipe"
	"github.com/df-mc/dragonfly/server/world"
)

func TestVanillaCraftingRecipes_IndependentOfRegistration(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	before := len(recipe.Recipes())
	for range 2 {
		found := false
		catalog, _ := recipe.VanillaCraftingRecipes()
		for _, r := range catalog {
			if len(r.Output()) != 1 || r.Output()[0].Empty() {
				continue
			}
			name, _ := r.Output()[0].Item().EncodeItem()
			if name == "minecraft:iron_pickaxe" && r.Block() == "crafting_table" {
				found = r.Input()[0] != nil
				r.Input()[0] = nil
				r.Output()[0] = r.Output()[0].Grow(-1)
				break
			}
		}
		if !found || len(recipe.Recipes()) != before {
			t.Fatal("expected a fresh iron pickaxe recipe without global registration")
		}
	}
}

func TestVanillaCraftingRecipes_IncompleteOutputs(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	_, incomplete := recipe.VanillaCraftingRecipes()
	for _, output := range incomplete {
		name, _ := output.Item().EncodeItem()
		if name == "minecraft:stick" {
			return
		}
	}
	t.Fatal("the unresolvable bamboo recipe must mark sticks as incomplete")
}
