package recipe_test

import (
	"os"
	"os/exec"
	"testing"

	_ "github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/item"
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

func TestVanillaCraftingRecipes_DetachesRegisteredBundle(t *testing.T) {
	const isolated = "bundle-registration"
	if os.Args[len(os.Args)-1] != isolated {
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "--", isolated)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("bundle registration test failed: %v\n%s", err, output)
		}
		return
	}
	world.DefaultBlockRegistry.Finalize()
	prototype := &catalogTestBundle{stored: 4}
	dyedPrototype := &catalogTestDyedBundle{stored: []int32{7}}
	world.RegisterItem(prototype)
	world.RegisterItem(dyedPrototype)
	findBundles := func() (plainOut, plainIn *catalogTestBundle, dyedOut *catalogTestDyedBundle) {
		catalog, _ := recipe.VanillaCraftingRecipes()
		for _, r := range catalog {
			if r.Block() != "crafting_table" || len(r.Output()) != 1 {
				continue
			}
			switch output := r.Output()[0].Item().(type) {
			case *catalogTestBundle:
				plainOut = output
			case *catalogTestDyedBundle:
				for _, input := range r.Input() {
					if stack, ok := input.(item.Stack); ok {
						if bundle, ok := stack.Item().(*catalogTestBundle); ok {
							plainIn, dyedOut = bundle, output
						}
					}
				}
			}
		}
		if plainOut == nil || plainIn == nil || dyedOut == nil {
			t.Fatal("missing craftable bundles or plain bundle dye ingredient")
		}
		return plainOut, plainIn, dyedOut
	}
	first, ingredient, dyed := findBundles()
	second, secondIngredient, secondDyed := findBundles()
	first.stored++
	ingredient.stored++
	dyed.stored[0]++
	if second.stored != 4 || secondIngredient.stored != 4 || prototype.stored != 4 {
		t.Fatal("changing a plain bundle output or ingredient changed another bundle")
	}
	if secondDyed.stored[0] != 7 || dyedPrototype.stored[0] != 7 {
		t.Fatal("changing a dyed bundle's contents changed another bundle")
	}
}

type catalogTestBundle struct{ stored int }

func (*catalogTestBundle) EncodeItem() (string, int16) { return "minecraft:bundle", 0 }

type catalogTestDyedBundle struct{ stored []int32 }

func (*catalogTestDyedBundle) EncodeItem() (string, int16) { return "minecraft:blue_bundle", 0 }

func (b *catalogTestDyedBundle) EncodeNBT() map[string]any { return map[string]any{"stored": b.stored} }

func (*catalogTestDyedBundle) DecodeNBT(data map[string]any) any {
	return &catalogTestDyedBundle{stored: data["stored"].([]int32)}
}

func TestVanillaCraftingRecipes_MarksUnimplementedMaps(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	entry, ok := world.VanillaItemEntryByName("minecraft:empty_map")
	if !ok {
		t.Fatal("empty maps are missing from the vanilla palette")
	}
	_, incomplete := recipe.VanillaCraftingRecipes()
	counts := map[int16]int{}
	for _, output := range incomplete {
		if rid, meta, known := world.ItemRuntimeID(output.Item()); known && rid == entry.RuntimeID {
			counts[meta]++
			if output.Count() != 1 {
				t.Fatalf("map marker has a count of %d, want 1", output.Count())
			}
		}
	}
	if counts[0] != 1 || counts[2] != 3 || len(counts) != 2 {
		t.Fatalf("crafting-table map markers by metadata = %v, want one ordinary map and three locator maps", counts)
	}
}
