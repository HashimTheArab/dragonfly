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

func TestVanillaCraftingRecipes_MetadataQualifiedIngredients(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	catalog, incomplete := recipe.VanillaCraftingRecipes()
	var cakes, bambooSticks int
	var redBanner bool
	for _, r := range catalog {
		if r.Block() != "crafting_table" {
			continue
		}
		output := r.Output()
		if len(output) == 0 || output[0].Empty() {
			continue
		}
		name, _ := output[0].Item().EncodeItem()
		switch name {
		case "minecraft:banner":
			_, meta := output[0].Item().EncodeItem()
			if meta == 1 && ingredientCount(r, "minecraft:red_wool") == 6 {
				redBanner = true
			}
		case "minecraft:cake":
			if len(output) != 2 || output[0].Count() != 1 || output[1].Count() != 3 {
				t.Fatalf("cake recipe has unexpected outputs: %v", output)
			}
			if bucket, meta := output[1].Item().EncodeItem(); bucket != "minecraft:bucket" || meta != 0 {
				t.Fatalf("cake recipe returns %s:%d, want minecraft:bucket:0", bucket, meta)
			}
			if n := ingredientCount(r, "minecraft:milk_bucket"); n != 3 {
				t.Fatalf("cake recipe uses %d milk buckets, want 3", n)
			}
			cakes++
		case "minecraft:stick":
			if ingredientCount(r, "minecraft:bamboo") == 2 {
				bambooSticks++
			}
		}
	}
	if !redBanner {
		t.Error("red wool must produce a red banner after decoding banner data")
	}
	if cakes != 1 || bambooSticks != 1 {
		t.Errorf("found %d cake recipes and %d bamboo stick recipes, want one of each", cakes, bambooSticks)
	}
	for _, output := range incomplete {
		name, _ := output.Item().EncodeItem()
		if name == "minecraft:cake" || name == "minecraft:bucket" || name == "minecraft:stick" {
			t.Errorf("unexpected incomplete output %s", name)
		}
	}
}

func ingredientCount(r recipe.Recipe, name string) (count int) {
	for _, in := range r.Input() {
		if stack, ok := in.(item.Stack); ok && !stack.Empty() {
			if n, meta := stack.Item().EncodeItem(); n == name && meta == 0 {
				count += stack.Count()
			}
		}
	}
	return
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

func TestVanillaCraftingRecipes_RequiresExactMapOutput(t *testing.T) {
	const isolated = "ordinary-map-registration"
	if os.Args[len(os.Args)-1] != isolated {
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "--", isolated)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("map registration test failed: %v\n%s", err, output)
		}
		return
	}
	world.DefaultBlockRegistry.Finalize()
	world.RegisterItem(catalogTestMap(0))
	check := func(ordinary, locator, incompleteLocator int) {
		t.Helper()
		catalog, incomplete := recipe.VanillaCraftingRecipes()
		counts := map[int16]int{}
		for _, r := range catalog {
			if r.Block() != "crafting_table" {
				continue
			}
			for _, out := range r.Output() {
				if name, meta := out.Item().EncodeItem(); name == "minecraft:empty_map" {
					if _, exposed := out.Item().(catalogTestMap); exposed {
						t.Fatal("catalog exposed the registered item implementation")
					}
					counts[meta]++
				}
			}
		}
		var markers int
		for _, out := range incomplete {
			if name, meta := out.Item().EncodeItem(); name == "minecraft:empty_map" && meta == 2 {
				markers++
			}
		}
		if counts[0] != ordinary || counts[2] != locator || markers != incompleteLocator {
			t.Fatalf("craftable map outputs by metadata = %v, incomplete locator outputs = %d, want %d ordinary and %d locator outputs and %d locator markers", counts, markers, ordinary, locator, incompleteLocator)
		}
	}
	check(1, 0, 3)
	world.RegisterItem(catalogTestMap(2))
	check(1, 2, 1)
	world.RegisterItem(catalogTestMap(1))
	check(1, 3, 0)
}

type catalogTestMap int16

func (m catalogTestMap) EncodeItem() (string, int16) { return "minecraft:empty_map", int16(m) }
