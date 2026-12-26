package session

import (
	"reflect"
	"testing"

	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/item/enchantment"
	"github.com/df-mc/dragonfly/server/item/inventory"
	"github.com/df-mc/dragonfly/server/item/recipe"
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
