package recipe

import (
	"testing"

	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/item/potion"
	"github.com/df-mc/dragonfly/server/world"
)

// brewingTestNetherWart supplies the block-backed reagent without importing block,
// which itself imports recipe. All transformations still come from vanilla data.
type brewingTestNetherWart struct{}

// EncodeItem identifies the vanilla reagent used by the embedded recipes.
func (brewingTestNetherWart) EncodeItem() (string, int16) { return "minecraft:nether_wart", 0 }

// vanillaBrewingRecipes loads only the embedded brewing data, avoiding unrelated
// crafting recipes that require a fully initialised block registry.
func vanillaBrewingRecipes(t *testing.T, pluginRecipes ...Recipe) []Recipe {
	t.Helper()
	if _, ok := world.ItemByName("minecraft:nether_wart", 0); !ok {
		world.RegisterItem(brewingTestNetherWart{})
	}
	if _, ok := world.ItemByName("minecraft:redstone", 0); !ok {
		world.RegisterItem(item.RedstoneWire{})
	}
	previousRecipes, previousDynamic, previousIndex, previousReagent := recipes, dynamicRecipes, index, reagent
	recipes, dynamicRecipes = nil, nil
	index, reagent = make(map[string]map[string]Recipe), make(map[string]item.Stack)
	t.Cleanup(func() {
		recipes, dynamicRecipes, index, reagent = previousRecipes, previousDynamic, previousIndex, previousReagent
	})
	for _, recipe := range pluginRecipes {
		Register(recipe)
	}
	registerVanillaPotions()
	return Recipes()
}

// assertBrewingItem compares both potion container and variant, including ordinary reagent identities.
func assertBrewingItem(t *testing.T, got, want world.Item) {
	t.Helper()
	gotName, gotMeta := got.EncodeItem()
	wantName, wantMeta := want.EncodeItem()
	if gotName != wantName || gotMeta != wantMeta {
		t.Fatalf("item = %s:%d, want %s:%d", gotName, gotMeta, wantName, wantMeta)
	}
}

func TestBrewingSteps_VanillaRoutes(t *testing.T) {
	available := vanillaBrewingRecipes(t)
	water := item.Potion{Type: potion.Water()}
	for _, test := range []struct {
		name     string
		input    world.Item
		output   world.Item
		reagents []world.Item
	}{
		{"strength", water, item.Potion{Type: potion.Strength()}, []world.Item{brewingTestNetherWart{}, item.BlazePowder{}}},
		{"weakness direct", water, item.Potion{Type: potion.Weakness()}, []world.Item{item.FermentedSpiderEye{}}},
		{"splash strength", item.Potion{Type: potion.Strength()}, item.SplashPotion{Type: potion.Strength()}, []world.Item{item.Gunpowder{}}},
		{"lingering strong strength", item.Potion{Type: potion.StrongStrength()}, item.LingeringPotion{Type: potion.StrongStrength()}, []world.Item{item.Gunpowder{}, item.DragonBreath{}}},
		{"lingering long weakness", item.SplashPotion{Type: potion.LongWeakness()}, item.LingeringPotion{Type: potion.LongWeakness()}, []world.Item{item.DragonBreath{}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			steps, ok := BrewingSteps(test.input, test.output, available)
			if !ok || len(steps) != len(test.reagents) {
				t.Fatalf("BrewingSteps = %v, %v; want %d steps", steps, ok, len(test.reagents))
			}
			current := test.input
			for i, step := range steps {
				if !ValidBrewingReagent(step.Reagent) {
					t.Fatalf("step %d reagent %v cannot be inserted by a hopper", i, step.Reagent)
				}
				assertBrewingItem(t, step.Input, current)
				assertBrewingItem(t, step.Reagent, test.reagents[i])
				result, performed := Perform("brewing_stand", step.Input, step.Reagent)
				if !performed || len(result) != 1 {
					t.Fatalf("step %d cannot be performed: %v, %v", i, result, performed)
				}
				assertBrewingItem(t, step.Output, result[0].Item())
				current = step.Output
			}
			assertBrewingItem(t, current, test.output)
		})
	}
}

func TestBrewingSteps_AvailableCatalog(t *testing.T) {
	water := item.Potion{Type: potion.Water()}
	strength := item.Potion{Type: potion.Strength()}
	custom := NewPotion(item.NewStack(water, 1), item.NewStack(item.Diamond{}, 1), item.NewStack(strength, 1))
	for _, test := range []struct {
		name      string
		input     world.Item
		output    world.Item
		available []Recipe
		want      bool
		count     int
	}{
		{"empty catalog", water, strength, nil, false, 0},
		{"already target", strength, strength, nil, true, 0},
		{"custom route", water, strength, []Recipe{custom}, true, 1},
		{"omitted vanilla route", water, item.Potion{Type: potion.Weakness()}, []Recipe{custom}, false, 0},
		{"non brewing recipe", water, strength, []Recipe{NewShapeless([]Item{item.NewStack(water, 1), item.NewStack(item.Diamond{}, 1)}, item.NewStack(strength, 1), "crafting_table")}, false, 0},
		{"nil input", nil, strength, []Recipe{custom}, false, 0},
		{"nil output", water, nil, []Recipe{custom}, false, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			steps, ok := BrewingSteps(test.input, test.output, test.available)
			if ok != test.want || len(steps) != test.count {
				t.Fatalf("BrewingSteps = %v, %v; want %d steps, %v", steps, ok, test.count, test.want)
			}
			if test.name == "custom route" {
				assertBrewingItem(t, steps[0].Reagent, item.Diamond{})
				assertBrewingItem(t, steps[0].Output, strength)
			}
		})
	}
}

func TestBrewingSteps_UnbrewableOutput(t *testing.T) {
	available := vanillaBrewingRecipes(t)
	for _, output := range []world.Item{item.Potion{Type: potion.Wither()}, item.Diamond{}} {
		steps, ok := BrewingSteps(item.Potion{Type: potion.Water()}, output, available)
		if ok || len(steps) != 0 {
			t.Fatalf("BrewingSteps to %v = %v, %v; want no route", output, steps, ok)
		}
	}
}

func TestBrewingSteps_UnimplementedEffects(t *testing.T) {
	available := vanillaBrewingRecipes(t)
	freezing := item.Potion{Type: potion.Freezing()}
	for _, test := range []struct {
		output  world.Item
		reagent world.Item
	}{
		{item.Potion{Type: potion.LongFreezing()}, item.RedstoneWire{}},
		{item.SplashPotion{Type: potion.Freezing()}, item.Gunpowder{}},
	} {
		if steps, ok := BrewingSteps(freezing, test.output, available); ok {
			t.Errorf("vanilla brewing advertised a route to %v: %v", test.output, steps)
		}
		for _, ingredients := range [][]world.Item{{freezing, test.reagent}, {test.reagent, freezing}} {
			if output, ok := Perform("brewing_stand", ingredients...); ok {
				t.Errorf("vanilla brewing produced %v from %v", output, ingredients)
			}
		}
	}
	splash := item.SplashPotion{Type: potion.Freezing()}
	remote := NewPotionContainerChange(item.Potion{}, item.SplashPotion{}, item.NewStack(item.Gunpowder{}, 1))
	if steps, ok := BrewingSteps(&freezing, splash, []Recipe{remote}); !ok || len(steps) != 1 {
		t.Fatalf("remote brewing to %v = %v, %v; want one step", splash, steps, ok)
	}

	healing := item.Potion{Type: potion.Healing()}
	reagent := item.RedstoneWire{}
	Register(NewPotion(item.NewStack(freezing, 1), item.NewStack(reagent, 1), item.NewStack(healing, 1)))
	out, ok := Perform("brewing_stand", &freezing, reagent)
	if !ok || len(out) != 1 {
		t.Fatalf("custom brewing = %v, %v; want one result", out, ok)
	}
	assertBrewingItem(t, out[0].Item(), healing)
}

func TestBrewingSteps_CustomContainerConversionReplacesVanilla(t *testing.T) {
	reagent := item.Gunpowder{}
	override := NewPotionContainerChange(item.Potion{}, item.LingeringPotion{}, item.NewStack(reagent, 1))
	for _, test := range []struct {
		name          string
		pluginAtStart bool
	}{
		{"plugin registered before vanilla", true},
		{"plugin registered after vanilla", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.pluginAtStart {
				vanillaBrewingRecipes(t, override)
			} else {
				vanillaBrewingRecipes(t)
				Register(override)
			}
			for _, variant := range []potion.Potion{potion.Strength(), potion.Freezing()} {
				input := item.Potion{Type: variant}
				lingering := item.LingeringPotion{Type: variant}
				out, ok := Perform("brewing_stand", input, reagent)
				if !ok || len(out) != 1 {
					t.Fatalf("custom brewing = %v, %v; want one result", out, ok)
				}
				assertBrewingItem(t, out[0].Item(), lingering)

				steps, ok := BrewingSteps(input, lingering, Recipes())
				if !ok || len(steps) != 1 {
					t.Fatalf("custom one-step brewing = %v, %v; want one step", steps, ok)
				}
				assertBrewingItem(t, steps[0].Reagent, reagent)
			}
		})
	}
}

func TestBrewingSteps_VanillaConversionRejectsUnknownVariant(t *testing.T) {
	vanillaBrewingRecipes(t)
	unknown := item.Potion{Type: potion.From(49)}
	if out, ok := Perform("brewing_stand", unknown, item.Gunpowder{}); ok {
		t.Fatalf("vanilla brewing replaced an unknown potion with %v", out)
	}
}
