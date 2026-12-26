package recipe_test

import (
	"fmt"

	_ "github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/item/recipe"
	"github.com/df-mc/dragonfly/server/world"
)

func ExampleVanillaCraftingRecipes() {
	world.DefaultBlockRegistry.Finalize()
	catalog, _ := recipe.VanillaCraftingRecipes()
	fmt.Println(hasOutput(catalog, "minecraft:chest"))
	fmt.Println(hasOutput(catalog, "minecraft:cake"))
	// Output:
	// true
	// true
}

func hasOutput(catalog []recipe.Recipe, name string) bool {
	for _, r := range catalog {
		for _, stack := range r.Output() {
			if stack.Empty() {
				continue
			}
			if id, _ := stack.Item().EncodeItem(); id == name {
				return true
			}
		}
	}
	return false
}
