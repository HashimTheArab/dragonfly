package recipe

import (
	"github.com/df-mc/dragonfly/server/internal/sliceutil"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/item/potion"
	"github.com/df-mc/dragonfly/server/world"
	"slices"
	"sort"
	"strings"
	"unsafe"
)

// recipes is a list of each recipe.
var (
	recipes []Recipe
	// dynamicRecipes is a list of each dynamic recipe.
	dynamicRecipes []DynamicRecipe
	// index maps an input hash to output stacks for each PotionContainerChange and Potion recipe.
	index = make(map[string]map[string]Recipe)
	// reagent maps the item name and an item.Stack.
	reagent = make(map[string]item.Stack)
)

// Recipes returns each recipe in a slice.
func Recipes() []Recipe {
	catalog := make([]Recipe, 0, len(recipes))
	for _, recipe := range recipes {
		if change, ok := recipe.(PotionContainerChange); ok && change.vanilla {
			catalog = appendVanillaPotionConversions(catalog, change)
			continue
		}
		catalog = append(catalog, recipe)
	}
	return catalog
}

// DynamicRecipes returns each dynamic recipe in a slice.
func DynamicRecipes() []DynamicRecipe {
	return slices.Clone(dynamicRecipes)
}

// Register registers a new recipe.
func Register(recipe Recipe) {
	recipes = append(recipes, recipe)

	change, containerChange := recipe.(PotionContainerChange)
	_, exactPotion := recipe.(Potion)

	if exactPotion || change.vanilla {
		stack := recipe.Input()[1].(item.Stack)
		name, _ := stack.Item().EncodeItem()
		reagent[name] = stack
	}

	if containerChange || exactPotion {
		input := make([]world.Item, len(recipe.Input()))
		for i, stack := range recipe.Input() {
			if s, ok := stack.(item.Stack); ok {
				input[i] = s.Item()
			}
		}
		hash := hashItems(input, !containerChange)

		block := recipe.Block()
		if index[block] == nil {
			index[block] = make(map[string]Recipe)
		}
		if !change.vanilla || index[block][hash] == nil {
			index[block][hash] = recipe
		}
	}
}

// Perform performs the recipe with the given block and inputs and returns the outputs. If the inputs do not map to
// any outputs, false is returned for the second return value.
func Perform(block string, input ...world.Item) (output []item.Stack, ok bool) {
	blockInd, ok := index[block]
	if !ok {
		// Block specific index didn't exist.
		return nil, false
	}
	return performBrewing(blockInd, input...)
}

// performBrewing applies the same recipe lookup to registered and supplied recipes.
func performBrewing(blockInd map[string]Recipe, input ...world.Item) (output []item.Stack, ok bool) {
	r, ok := blockInd[hashItems(input, true)]
	if !ok {
		r, ok = blockInd[hashItems(input, false)]
		if !ok {
			return nil, false
		}
	}
	change, containerChange := r.(PotionContainerChange)
	if !containerChange {
		return slices.Clone(r.Output()), true
	}
	source, _ := change.Input()[0].(item.Stack).Item().EncodeItem()
	for _, in := range input {
		if in == nil {
			continue
		}
		name, meta := in.EncodeItem()
		if name != source {
			continue
		}
		if change.vanilla {
			variant := potion.From(int32(meta))
			if int16(variant.Uint8()) != meta || variant.HasUnimplementedEffects() || !slices.Contains(potion.All(), variant) {
				return nil, false
			}
		}
		out := change.Output()[0]
		target, _ := out.Item().EncodeItem()
		if converted, ok := world.ItemByName(target, meta); ok {
			out = item.NewStack(converted, out.Count())
		}
		return []item.Stack{out}, true
	}
	return nil, false
}

// hashItems hashes the given list of item types and returns it.
func hashItems(items []world.Item, useMeta bool) string {
	items = sliceutil.Filter(items, func(it world.Item) bool {
		return it != nil
	})
	sort.Slice(items, func(i, j int) bool {
		nameOne, metaOne := items[i].EncodeItem()
		nameTwo, metaTwo := items[j].EncodeItem()
		if nameOne == nameTwo {
			return metaOne < metaTwo
		}
		return nameOne < nameTwo
	})

	var b strings.Builder
	for _, it := range items {
		name, meta := it.EncodeItem()
		b.WriteString(name)
		if useMeta {
			a := *(*[2]byte)(unsafe.Pointer(&meta))
			b.Write(a[:])
		}
	}
	return b.String()
}

// ValidBrewingReagent checks if the world.Item is a brewing reagent.
func ValidBrewingReagent(i world.Item) bool {
	name, _ := i.EncodeItem()
	_, exists := reagent[name]
	return exists
}

// RegisterDynamic registers a new dynamic recipe. Dynamic recipes are not sent to the client
// and are validated server-side.
func RegisterDynamic(recipe DynamicRecipe) {
	dynamicRecipes = append(dynamicRecipes, recipe)
}
