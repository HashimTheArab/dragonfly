package recipe

import (
	_ "embed"

	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/item/potion"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

var (
	//go:embed crafting_data.nbt
	vanillaCraftingData []byte
	//go:embed smithing_data.nbt
	vanillaSmithingData []byte
	//go:embed smithing_trim_data.nbt
	vanillaSmithingTrimData []byte
	//go:embed potion_data.nbt
	vanillaPotionData []byte
)

// shapedRecipe is a recipe that must be crafted in a specific shape.
type shapedRecipe struct {
	Input    inputItems  `nbt:"input"`
	Output   outputItems `nbt:"output"`
	Block    string      `nbt:"block"`
	Width    int32       `nbt:"width"`
	Height   int32       `nbt:"height"`
	Priority int32       `nbt:"priority"`
}

// shapelessRecipe is a recipe that may be crafted without a strict shape.
type shapelessRecipe struct {
	Input    inputItems  `nbt:"input"`
	Output   outputItems `nbt:"output"`
	Block    string      `nbt:"block"`
	Priority int32       `nbt:"priority"`
}

// potionRecipe is a recipe that may be crafted in a brewing stand.
type potionRecipe struct {
	Input   inputItem  `nbt:"input"`
	Reagent inputItem  `nbt:"reagent"`
	Output  outputItem `nbt:"output"`
}

// potionContainerChangeRecipe is a recipe that may be crafted in a brewing stand.
type potionContainerChangeRecipe struct {
	Input   string    `nbt:"input"`
	Reagent inputItem `nbt:"reagent"`
	Output  string    `nbt:"output"`
}

// VanillaCraftingRecipes decodes the embedded crafting catalog without
// registering recipes. Each call returns fresh recipes. Stacks describe item
// names, metadata and counts. The catalog skips custom NBT decoding and
// does not retain registered item implementations.
// Resolve concrete ingredients through world.ItemByName before comparing them
// with inventory stacks that carry NBT. Preserve wildcard values with Stack.WithItem.
// The incomplete slice identifies crafting-table outputs with missing recipes.
//
// Standalone callers must import _ "github.com/df-mc/dragonfly/server/block"
// to register block items and call world.DefaultBlockRegistry.Finalize() before
// decoding. Without the import, recipes that use block items are skipped.
func VanillaCraftingRecipes() (catalog []Recipe, incomplete []item.Stack) {
	catalog = vanillaCraftingRecipes(recipeItemDecoder{
		inputByName: catalogInputByName,
		itemByName:  catalogItemByName,
		decode:      decodeCatalogItem,
	}, &incomplete)
	return catalog, incomplete
}

func vanillaCraftingRecipes(decoder recipeItemDecoder, incomplete *[]item.Stack) (catalog []Recipe) {
	var craftingRecipes struct {
		Shaped            []shapedRecipe    `nbt:"shaped"`
		Shapeless         []shapelessRecipe `nbt:"shapeless"`
		UserDataShapeless []shapelessRecipe `nbt:"shulker_box"`
		Multi             []string          `nbt:"multi"`
	}
	if err := nbt.Unmarshal(vanillaCraftingData, &craftingRecipes); err != nil {
		panic(err)
	}

	decode := func(block string, in inputItems, out outputItems) ([]Item, []item.Stack, bool) {
		input, inputsOK := in.Items(decoder)
		output, outputsOK := out.Stacks(decoder)
		if inputsOK && outputsOK {
			return input, output, true
		}
		if incomplete != nil && block == "crafting_table" {
			for _, raw := range out {
				if stack, ok := raw.craftingOutputMarker(); ok {
					*incomplete = append(*incomplete, stack)
				}
			}
		}
		return nil, nil, false
	}

	for _, id := range craftingRecipes.Multi {
		u, err := uuid.Parse(id)
		if err != nil {
			continue
		}
		catalog = append(catalog, NewMulti(u))
	}

	for _, s := range craftingRecipes.UserDataShapeless {
		input, output, ok := decode(s.Block, s.Input, s.Output)
		if !ok {
			continue
		}
		catalog = append(catalog, UserDataShapeless{recipe{
			input:    input,
			output:   output,
			block:    s.Block,
			priority: uint32(s.Priority),
		}})
	}

	for _, s := range craftingRecipes.Shapeless {
		input, output, ok := decode(s.Block, s.Input, s.Output)
		if !ok {
			continue
		}
		catalog = append(catalog, Shapeless{recipe{
			input:    input,
			output:   output,
			block:    s.Block,
			priority: uint32(s.Priority),
		}})
	}

	for _, s := range craftingRecipes.Shaped {
		input, output, ok := decode(s.Block, s.Input, s.Output)
		if !ok {
			continue
		}
		catalog = append(catalog, Shaped{
			shape: Shape{int(s.Width), int(s.Height)},
			recipe: recipe{
				input:    input,
				output:   output,
				block:    s.Block,
				priority: uint32(s.Priority),
			},
		})
	}

	return catalog
}

// registerVanilla can be called to register all vanilla recipes from the generated data files.
// noinspection GoUnusedFunction
//
//lint:ignore U1000 Function is used through compiler directives.
func registerVanilla() {
	for _, r := range vanillaCraftingRecipes(registeredRecipeItems, nil) {
		Register(r)
	}

	var smithingRecipes []shapelessRecipe
	if err := nbt.Unmarshal(vanillaSmithingData, &smithingRecipes); err != nil {
		panic(err)
	}

	for _, s := range smithingRecipes {
		input, ok := s.Input.Items(registeredRecipeItems)
		output, okTwo := s.Output.Stacks(registeredRecipeItems)
		if !ok || !okTwo {
			// This can be expected to happen - refer to the comment above.
			continue
		}
		Register(SmithingTransform{recipe{
			input:    input,
			output:   output,
			block:    s.Block,
			priority: uint32(s.Priority),
		}})
	}

	var smithingTrimRecipes []shapelessRecipe
	if err := nbt.Unmarshal(vanillaSmithingTrimData, &smithingTrimRecipes); err != nil {
		panic(err)
	}

	for _, s := range smithingTrimRecipes {
		input, ok := s.Input.Items(registeredRecipeItems)
		if !ok {
			// This can be expected to happen - refer to the comment above.
			continue
		}
		Register(SmithingTrim{recipe{
			input:    input,
			block:    s.Block,
			priority: uint32(s.Priority),
		}})
	}

	registerVanillaPotions()
	RegisterDynamic(NewDecoratedPotRecipe())
}

func registerVanillaPotions() {
	var potionRecipes struct {
		Potions          []potionRecipe                `nbt:"potions"`
		ContainerChanges []potionContainerChangeRecipe `nbt:"container_changes"`
	}

	if err := nbt.Unmarshal(vanillaPotionData, &potionRecipes); err != nil {
		panic(err)
	}

	for _, r := range potionRecipes.Potions {
		if potion.From(r.Output.Meta).HasUnimplementedEffects() {
			continue
		}
		input, inputOK := r.Input.Item(registeredRecipeItems)
		reagent, reagentOK := r.Reagent.Item(registeredRecipeItems)
		output, outputOK := r.Output.Stack(registeredRecipeItems)
		if inputOK && reagentOK && outputOK {
			Register(NewPotion(input, reagent, output))
		}
	}

	for _, c := range potionRecipes.ContainerChanges {
		input, inputOK := world.ItemByName(c.Input, 0)
		reagent, reagentOK := c.Reagent.Item(registeredRecipeItems)
		output, outputOK := world.ItemByName(c.Output, 0)
		if inputOK && reagentOK && outputOK {
			change := NewPotionContainerChange(input, output, reagent.(item.Stack))
			change.vanilla = true
			Register(change)
		}
	}
}

func appendVanillaPotionConversions(catalog []Recipe, change PotionContainerChange) []Recipe {
	inputBase, reagent := change.Input()[0].(item.Stack), change.Input()[1].(item.Stack)
	inputName, _ := inputBase.Item().EncodeItem()
	registered := index[change.Block()]
	active, _ := registered[hashItems([]world.Item{inputBase.Item(), reagent.Item()}, false)].(PotionContainerChange)
	if !active.vanilla {
		return catalog
	}
	for _, variant := range potion.All() {
		input, ok := world.ItemByName(inputName, int16(variant.Uint8()))
		if !ok || registered[hashItems([]world.Item{input, reagent.Item()}, true)] != nil {
			continue
		}
		if out, ok := performBrewing(registered, input, reagent.Item()); ok {
			catalog = append(catalog, NewPotion(item.NewStack(input, inputBase.Count()), reagent, out[0]))
		}
	}
	return catalog
}
