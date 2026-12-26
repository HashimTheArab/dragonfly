package recipe_test

import (
	"os"
	"os/exec"
	"testing"
	"unique"

	_ "github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/item/recipe"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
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
	dyedPrototype := &catalogTestDyedBundle{Stored: []int32{7}, Colours: []byte{3}}
	world.RegisterItem(prototype)
	world.RegisterItem(dyedPrototype)
	world.RegisterItem(&catalogTestReceiverOnlyBundle{stored: []int32{9}})
	findBundles := func() (plainOut, plainIn *catalogTestBundle, dyedOut *catalogTestDyedBundle) {
		catalog, incomplete := recipe.VanillaCraftingRecipes()
		marked := false
		for _, marker := range incomplete {
			if name, _ := marker.Item().EncodeItem(); name == "minecraft:red_bundle" {
				marked = true
			}
		}
		if !marked {
			t.Fatal("bundle with receiver-only contents must be marked incomplete")
		}
		for _, r := range catalog {
			if r.Block() != "crafting_table" || len(r.Output()) != 1 {
				continue
			}
			switch output := r.Output()[0].Item().(type) {
			case *catalogTestReceiverOnlyBundle:
				t.Fatal("catalog exposed a bundle with receiver-only contents")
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
	dyed.Stored[0]++
	if second.stored != 4 || secondIngredient.stored != 4 || prototype.stored != 4 {
		t.Fatal("changing a plain bundle output or ingredient changed another bundle")
	}
	if secondDyed.Stored[0] != 7 || dyedPrototype.Stored[0] != 7 {
		t.Fatal("changing a dyed bundle's contents changed another bundle")
	}
	if len(dyed.Colours) != 1 || len(secondDyed.Colours) != 1 {
		t.Fatal("decoding a dyed bundle lost colours retained by its decoder")
	}
	dyed.Colours[0]++
	if secondDyed.Colours[0] != 3 || dyedPrototype.Colours[0] != 3 {
		t.Fatal("changing a dyed bundle's retained colours changed another bundle")
	}
}

type catalogTestBundle struct{ stored int }

func (*catalogTestBundle) EncodeItem() (string, int16) { return "minecraft:bundle", 0 }

type catalogTestDyedBundle struct {
	Stored  []int32
	Colours []byte
}

func (*catalogTestDyedBundle) EncodeItem() (string, int16) { return "minecraft:blue_bundle", 0 }

func (b *catalogTestDyedBundle) EncodeNBT() map[string]any { return map[string]any{"stored": b.Stored} }

func (b catalogTestDyedBundle) DecodeNBT(data map[string]any) any {
	if b.Stored == nil {
		b.Stored = data["stored"].([]int32)
	}
	return &b
}

type catalogTestReceiverOnlyBundle struct{ stored []int32 }

func (*catalogTestReceiverOnlyBundle) EncodeItem() (string, int16) { return "minecraft:red_bundle", 0 }

func (b *catalogTestReceiverOnlyBundle) EncodeNBT() map[string]any {
	return map[string]any{"stored": b.stored}
}

func (b *catalogTestReceiverOnlyBundle) DecodeNBT(map[string]any) any {
	return &catalogTestReceiverOnlyBundle{stored: b.stored}
}

func TestVanillaCraftingRecipes_DetachesTypedBundleNBT(t *testing.T) {
	const isolated = "typed-bundle-registration"
	if os.Args[len(os.Args)-1] != isolated {
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "--", isolated)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("typed bundle registration test failed: %v\n%s", err, output)
		}
		return
	}
	world.DefaultBlockRegistry.Finalize()
	prototype := &catalogTestTypedBundle{contents: catalogTestBundleContents{Stored: []int32{7}}}
	if _, err := nbt.Marshal(prototype.EncodeNBT()); err != nil {
		t.Fatalf("bundle contents must be valid NBT: %v", err)
	}
	world.RegisterItem(prototype)
	find := func() *catalogTestTypedBundle {
		t.Helper()
		catalog, _ := recipe.VanillaCraftingRecipes()
		for _, r := range catalog {
			for _, output := range r.Output() {
				if bundle, ok := output.Item().(*catalogTestTypedBundle); ok {
					return bundle
				}
			}
		}
		t.Fatal("missing craftable bundle with typed NBT")
		return nil
	}
	first, second := find(), find()
	first.contents.Stored[0]++
	if got := second.contents.Stored[0]; got != 7 {
		t.Errorf("mutating the first bundle changed the second bundle's contents to %d", got)
	}
	if got := prototype.contents.Stored[0]; got != 7 {
		t.Errorf("mutating the catalog bundle changed the registry prototype's contents to %d", got)
	}
}

type catalogTestBundleContents struct{ Stored []int32 }

type catalogTestTypedBundle struct{ contents catalogTestBundleContents }

func (*catalogTestTypedBundle) EncodeItem() (string, int16) { return "minecraft:bundle", 0 }

func (b *catalogTestTypedBundle) EncodeNBT() map[string]any {
	return map[string]any{"contents": b.contents}
}

func (*catalogTestTypedBundle) DecodeNBT(data map[string]any) any {
	return &catalogTestTypedBundle{contents: data["contents"].(catalogTestBundleContents)}
}

func TestVanillaCraftingRecipes_DetectsRegisteredItemsInDecodedBundle(t *testing.T) {
	const isolated = "nested-item-registration"
	if os.Args[len(os.Args)-1] != isolated {
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "--", isolated)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("nested item registration test failed: %v\n%s", err, output)
		}
		return
	}
	world.DefaultBlockRegistry.Finalize()
	mutable := &catalogTestStoredMap{state: 1}
	fresh := newCatalogTestFreshStoredMap(2)
	world.RegisterItem(mutable)
	world.RegisterItem(fresh)
	world.RegisterItem(&catalogTestStackBundle{
		name: unique.Make(catalogTestBundleName("minecraft:bundle")), stored: []item.Stack{item.NewStack(fresh, 1)},
	})
	world.RegisterItem(&catalogTestStackBundle{
		name: unique.Make(catalogTestBundleName("minecraft:blue_bundle")), stored: []item.Stack{item.NewStack(&catalogTestStoredMap{state: 1}, 1)},
	})
	find := func() *catalogTestFreshStoredMap {
		t.Helper()
		catalog, incomplete := recipe.VanillaCraftingRecipes()
		var plain *catalogTestFreshStoredMap
		for _, r := range catalog {
			if r.Block() != "crafting_table" {
				continue
			}
			for _, output := range r.Output() {
				bundle, ok := output.Item().(*catalogTestStackBundle)
				if !ok {
					continue
				}
				if bundle.name.Value() == "minecraft:blue_bundle" {
					if bundle.stored[0].Item() == mutable {
						t.Error("decoded bundle exposed the registered map")
					} else {
						t.Error("bundle with a decoder that shares state was included")
					}
				} else if bundle.stored[0].Count() == 1 {
					plain, _ = bundle.stored[0].Item().(*catalogTestFreshStoredMap)
				}
			}
		}
		var marker bool
		for _, output := range incomplete {
			name, _ := output.Item().EncodeItem()
			switch name {
			case "minecraft:bundle":
				t.Error("an immutable bundle name should not make the recipe incomplete")
			case "minecraft:blue_bundle":
				marker = true
			}
		}
		if !marker {
			t.Error("expected an incomplete blue bundle output")
		}
		if plain == nil {
			t.Fatal("missing plain bundle with an independently decoded stack")
		}
		return plain
	}
	first, second := find(), find()
	first.state++
	if second.state != 2 || fresh.state != 2 {
		t.Fatal("changing a stored map altered another bundle or the registry")
	}
}

type catalogTestStoredMap struct{ state int }

func (*catalogTestStoredMap) EncodeItem() (string, int16) { return "minecraft:empty_map", 0 }

type catalogTestFreshStoredMap struct {
	name  unique.Handle[string]
	state int32
}

func newCatalogTestFreshStoredMap(state int32) *catalogTestFreshStoredMap {
	return &catalogTestFreshStoredMap{name: unique.Make("minecraft:empty_map"), state: state}
}

func (m *catalogTestFreshStoredMap) EncodeItem() (string, int16) { return m.name.Value(), 1 }

func (m *catalogTestFreshStoredMap) EncodeNBT() map[string]any {
	return map[string]any{"state": m.state}
}

func (*catalogTestFreshStoredMap) DecodeNBT(data map[string]any) any {
	return newCatalogTestFreshStoredMap(data["state"].(int32))
}

type catalogTestBundleName string

type catalogTestStackBundle struct {
	name   unique.Handle[catalogTestBundleName]
	stored []item.Stack
}

func (b *catalogTestStackBundle) EncodeItem() (string, int16) { return string(b.name.Value()), 0 }

func (b *catalogTestStackBundle) EncodeNBT() map[string]any {
	return map[string]any{"name": string(b.name.Value()), "stored": item.WriteNBT(b.stored[0], true)}
}

func (*catalogTestStackBundle) DecodeNBT(data map[string]any) any {
	return &catalogTestStackBundle{
		name:   unique.Make(catalogTestBundleName(data["name"].(string))),
		stored: []item.Stack{item.ReadNBT(data["stored"].(map[string]any), nil)},
	}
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
