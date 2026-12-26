package session

import (
	"reflect"
	"testing"

	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/item/enchantment"
	"github.com/df-mc/dragonfly/server/item/inventory"
	"github.com/df-mc/dragonfly/server/item/recipe"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

func TestHandleCraft_ValidatesWholeGridBeforeConsumption(t *testing.T) {
	apple, bread := item.NewStack(item.Apple{}, 1), item.NewStack(item.Bread{}, 1)
	output := item.NewStack(item.Stick{}, 1)
	for _, shapeless := range []bool{false, true} {
		for _, large := range []bool{false, true} {
			for _, tt := range []struct {
				name  string
				cells map[int]item.Stack
				ok    bool
			}{
				{"mirrored", map[int]item.Stack{0: bread.Grow(2), 1: apple.Grow(2)}, true},
				{"missing ingredient", map[int]item.Stack{0: apple.Grow(2)}, false},
				{"insufficient batch count", map[int]item.Stack{0: apple, 1: bread.Grow(2)}, false},
				{"wrong shape", map[int]item.Stack{0: apple.Grow(2), 2: bread.Grow(2)}, false},
				{"extra item", map[int]item.Stack{0: apple.Grow(2), 1: bread.Grow(2), 2: apple}, false},
			} {
				t.Run(tt.name+map[bool]string{false: "/small", true: "/large"}[large]+map[bool]string{false: "/shaped", true: "/shapeless"}[shapeless], func(t *testing.T) {
					s := &Session{ui: inventory.New(54, nil), recipes: map[uint32]recipe.Recipe{1: recipe.NewShaped([]recipe.Item{apple, bread}, output, recipe.NewShape(2, 1), "crafting_table")}}
					if shapeless {
						s.recipes[1] = recipe.NewShapeless([]recipe.Item{apple, bread}, output, "crafting_table")
					}
					want := tt.ok || shapeless && tt.name == "wrong shape"
					if large {
						s.openedContainerID.Store(1)
					}
					offset := int(s.craftingOffset())
					for slot, st := range tt.cells {
						if err := s.ui.SetItem(offset+slot, st); err != nil {
							t.Fatal(err)
						}
					}
					before := s.ui.Slots()
					h := &ItemStackRequestHandler{changes: make(map[byte]map[byte]changeInfo), responseChanges: make(map[int32]map[*inventory.Inventory]map[byte]responseChange)}
					err := h.handleCraft(&protocol.CraftRecipeStackRequestAction{RecipeNetworkID: 1, NumberOfCrafts: 2}, s, nil)
					if (err == nil) != want {
						t.Fatalf("err=%v, want success=%v", err, want)
					}
					if !want {
						if !reflect.DeepEqual(before, s.ui.Slots()) || len(h.changes) != 0 {
							t.Fatal("failed match mutated inventory")
						}
						return
					}
					for slot := range tt.cells {
						st, _ := s.ui.Item(offset + slot)
						if st.Count() != 1 {
							t.Fatalf("slot %d remaining count=%d", slot, st.Count())
						}
					}
					st, _ := s.ui.Item(CraftingResult)
					if !st.Comparable(output) || st.Count() != 2 {
						t.Fatalf("unexpected output %v", st)
					}
				})
			}
		}
	}
}

func TestWorkstationResults(t *testing.T) {
	sword := item.NewStack(item.Sword{Tier: item.ToolTierDiamond}, 1).Damage(10)
	diamonds := item.NewStack(item.Diamond{}, 3)
	repaired, left, cost, err := AnvilResult(sword, diamonds, []string{"Keep"}, 0)
	if err != nil || cost != 2 || left.Count() != 2 || repaired.CustomName() != "Keep" || repaired.Durability() != sword.MaxDurability() {
		t.Fatalf("anvil = %v, remaining %v, cost %d, error %v", repaired, left, cost, err)
	}
	if _, _, _, err := AnvilResult(sword, item.Stack{}, []string{"Keep"}, -1); err == nil {
		t.Fatal("accepted a negative name index")
	}
	book := item.NewStack(item.EnchantedBook{}, 1).WithEnchantments(item.NewEnchantment(enchantment.Sharpness, 1))
	plain, before, err := GrindstoneResult(item.Stack{}, book)
	if _, ok := plain.Item().(item.Book); !ok || err != nil || len(before.Enchantments()) != 1 || len(plain.Enchantments()) != 0 {
		t.Fatalf("grindstone = %v, before %v, error %v", plain, before, err)
	}
	upgraded, err := SmithingResult(repaired, item.NewStack(item.NetheriteIngot{}, 1), item.NewStack(item.SmithingTemplate{Template: item.TemplateNetheriteUpgrade()}, 1), item.Sword{Tier: item.ToolTierNetherite})
	if err != nil || upgraded.CustomName() != "Keep" || upgraded.Item() != (item.Sword{Tier: item.ToolTierNetherite}) {
		t.Fatalf("smithing = %v, error %v", upgraded, err)
	}
}

func TestWorkstationAnvilRejectsPriorWorkWithoutAction(t *testing.T) {
	input := item.NewStack(item.Sword{Tier: item.ToolTierDiamond}, 1).WithAnvilCost(1)
	result, remaining, cost, err := AnvilResult(input, item.Stack{}, nil, 0)
	if err == nil || !result.Empty() || !remaining.Empty() || cost != 0 {
		t.Fatalf("empty action = %v, remaining %v, cost %d, error %v", result, remaining, cost, err)
	}
}

func TestWorkstationResultLoreIsIndependent(t *testing.T) {
	input := item.NewStack(item.Sword{Tier: item.ToolTierDiamond}, 1).WithLore("original")
	material := item.NewStack(item.NetheriteIngot{}, 1)
	template := item.NewStack(item.SmithingTemplate{Template: item.TemplateNetheriteUpgrade()}, 1)
	for _, tc := range []struct {
		name    string
		preview func(t *testing.T) item.Stack
	}{
		{"anvil", func(t *testing.T) item.Stack {
			result, _, _, err := AnvilResult(input, item.Stack{}, []string{"name"}, 0)
			if err != nil {
				t.Fatal(err)
			}
			return result
		}},
		{"grindstone", func(t *testing.T) item.Stack {
			result, before, err := GrindstoneResult(input, item.Stack{})
			if err != nil {
				t.Fatal(err)
			}
			before.Lore()[0] = "edited XP source"
			return result
		}},
		{"smithing", func(t *testing.T) item.Stack {
			result, err := SmithingResult(input, material, template, item.Sword{Tier: item.ToolTierNetherite})
			if err != nil {
				t.Fatal(err)
			}
			return result
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input = input.WithLore("original")
			first, second := tc.preview(t), tc.preview(t)
			if got := first.Lore()[0]; got != "original" {
				t.Errorf("first result lore = %q, want original", got)
			}
			first.Lore()[0] = "edited output"
			if second.Lore()[0] != "original" || input.Lore()[0] != "original" {
				t.Fatalf("editing a result changed another stack: second=%q, input=%q", second.Lore()[0], input.Lore()[0])
			}
		})
	}
}

func TestWorkstationPreviewsDoNotAllocateStackIDs(t *testing.T) {
	input := item.NewStack(item.Sword{Tier: item.ToolTierDiamond}, 2).Damage(10)
	diamonds := item.NewStack(item.Diamond{}, 3)
	ingot := item.NewStack(item.NetheriteIngot{}, 1)
	template := item.NewStack(item.SmithingTemplate{Template: item.TemplateNetheriteUpgrade()}, 1)
	upgrade := item.Sword{Tier: item.ToolTierNetherite}

	before := item_id(item.NewStack(item.Stick{}, 1))
	first, err := SmithingResult(input, ingot, template, upgrade)
	if err != nil {
		t.Fatal(err)
	}
	second, err := SmithingResult(input, ingot, template, upgrade)
	if err != nil {
		t.Fatal(err)
	}
	after := item_id(item.NewStack(item.Stick{}, 1))
	if after != before+1 {
		t.Errorf("smithing previews used %d network IDs", after-before-1)
	}
	_, _, _, err = AnvilResult(input, diamonds, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if next := item_id(item.NewStack(item.Stick{}, 1)); next != after+1 {
		t.Errorf("anvil preview used %d network IDs", next-after-1)
	}
	firstID, secondID := item_id(first), item_id(second)
	if firstID <= 0 || secondID <= 0 || firstID == secondID || firstID != item_id(first) || firstID == item_id(input) {
		t.Fatalf("published previews have invalid IDs: first=%d, second=%d, input=%d", firstID, secondID, item_id(input))
	}
	if first.Count() != 1 || second.Count() != 1 || input.Count() != 2 {
		t.Fatalf("smithing previews changed input count or returned multiple items: first=%d, second=%d, input=%d", first.Count(), second.Count(), input.Count())
	}
}

func TestWorkstationSmithingPreservesTrim(t *testing.T) {
	trim := item.ArmourTrim{Template: item.TemplateSentry(), Material: item.GoldIngot{}}
	input := item.NewStack(item.Chestplate{Tier: item.ArmourTierDiamond{}, Trim: trim}, 1).Damage(10).WithCustomName("Keep")
	material := item.NewStack(item.NetheriteIngot{}, 1)
	template := item.NewStack(item.SmithingTemplate{Template: item.TemplateNetheriteUpgrade()}, 1)
	upgrade := item.Chestplate{Tier: item.ArmourTierNetherite{}}
	result, err := SmithingResult(input, material, template, upgrade)
	upgrade.Trim = trim
	if err != nil || result.Item() != upgrade || result.CustomName() != "Keep" || result.MaxDurability()-result.Durability() != 10 {
		t.Fatalf("trimmed upgrade = %v, error %v", result, err)
	}
	upgrade.Trim = item.ArmourTrim{Template: item.TemplateCoast(), Material: item.IronIngot{}}
	result, err = SmithingResult(input, material, template, upgrade)
	if err != nil || result.Item() != upgrade {
		t.Fatalf("upgrade with a recipe-defined trim = %v, error %v", result, err)
	}
	trimTemplate := item.NewStack(item.SmithingTemplate{Template: item.TemplateCoast()}, 1)
	result, err = SmithingResult(input, material, trimTemplate, nil)
	want := item.Chestplate{Tier: item.ArmourTierDiamond{}, Trim: item.ArmourTrim{Template: item.TemplateCoast(), Material: item.NetheriteIngot{}}}
	if err != nil || result.Item() != want {
		t.Fatalf("retrimmed armour = %v, error %v", result, err)
	}
	if _, err := SmithingResult(input, item.Stack{}, trimTemplate, nil); err == nil {
		t.Fatal("accepted a trim with missing material")
	}
}

func TestSession_WorkstationSmithingMatchesOptionalTemplate(t *testing.T) {
	w := world.Config{Synchronous: true}.New()
	t.Cleanup(func() { _ = w.Close() })
	input := item.NewStack(item.Sword{Tier: item.ToolTierDiamond}, 1)
	material := item.NewStack(item.NetheriteIngot{}, 1)
	template := item.NewStack(item.SmithingTemplate{Template: item.TemplateNetheriteUpgrade()}, 1)
	output := item.NewStack(item.Sword{Tier: item.ToolTierNetherite}, 1)
	pos := cube.Pos{0, 64, 0}
	w.Do(func(tx *world.Tx) {
		tx.SetBlock(pos, block.SmithingTable{}, nil)
		for _, tc := range []struct {
			name                              string
			expectedTemplate, givenTemplate   item.Stack
			optionalMaterial, missingMaterial bool
			ok                                bool
		}{
			{name: "matched empty template", ok: true},
			{name: "required template missing", expectedTemplate: template},
			{name: "unexpected template", givenTemplate: template},
			{name: "matched required template", expectedTemplate: template, givenTemplate: template, ok: true},
			{name: "matched empty addition", optionalMaterial: true, missingMaterial: true, ok: true},
			{name: "required addition missing", missingMaterial: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				expectedMaterial, givenMaterial := material, material.Grow(1)
				if tc.optionalMaterial {
					expectedMaterial = item.Stack{}
				}
				if tc.missingMaterial {
					givenMaterial = item.Stack{}
				}
				s := &Session{ui: inventory.New(54, nil), recipes: map[uint32]recipe.Recipe{
					1: recipe.NewSmithingTransform(input, expectedMaterial, tc.expectedTemplate, output, "smithing_table"),
				}}
				s.openedPos.Store(&pos)
				s.containerOpened.Store(true)
				for slot, stack := range map[int]item.Stack{
					smithingInputSlot: input, smithingMaterialSlot: givenMaterial, smithingTemplateSlot: tc.givenTemplate,
				} {
					if err := s.ui.SetItem(slot, stack); err != nil {
						t.Fatal(err)
					}
				}
				before := s.ui.Slots()
				h := &ItemStackRequestHandler{changes: make(map[byte]map[byte]changeInfo), responseChanges: make(map[int32]map[*inventory.Inventory]map[byte]responseChange)}
				err := h.handleSmithing(&protocol.CraftRecipeStackRequestAction{RecipeNetworkID: 1}, s, tx)
				if (err == nil) != tc.ok {
					t.Fatalf("smithing error = %v, want success=%t", err, tc.ok)
				}
				after := s.ui.Slots()
				if !tc.ok {
					if !reflect.DeepEqual(before, after) || len(h.changes) != 0 {
						t.Fatal("failed smithing match changed inventory")
					}
					return
				}
				if !after[smithingInputSlot].Empty() || !after[smithingTemplateSlot].Empty() ||
					!after[smithingMaterialSlot].Equal(givenMaterial.Grow(-1)) || !after[CraftingResult].Equal(output) {
					t.Fatal("smithing did not consume one of each supplied ingredient and create the output")
				}
			})
		}
	})
}
