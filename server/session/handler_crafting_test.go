package session

import (
	"encoding/gob"
	"fmt"
	"net/netip"
	"reflect"
	"sync"
	"testing"

	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/entity"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/item/enchantment"
	"github.com/df-mc/dragonfly/server/item/inventory"
	"github.com/df-mc/dragonfly/server/item/recipe"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

func TestHandleCraft_ValidatesWholeGridBeforeConsumption(t *testing.T) {
	w := world.Config{Synchronous: true}.New()
	t.Cleanup(func() { _ = w.Close() })
	pos := cube.Pos{0, 64, 0}
	w.Do(func(tx *world.Tx) { tx.SetBlock(pos, block.CraftingTable{}, nil) })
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
						s.openedContainerID.Store(protocol.ContainerTypeWorkbench)
						s.containerOpened.Store(true)
						s.openedPos.Store(&pos)
					}
					offset := int(s.craftingOffset())
					for slot, st := range tt.cells {
						if err := s.ui.SetItem(offset+slot, st); err != nil {
							t.Fatal(err)
						}
					}
					before := s.ui.Slots()
					h := &ItemStackRequestHandler{changes: make(map[byte]map[byte]changeInfo), responseChanges: make(map[int32]map[*inventory.Inventory]map[byte]responseChange)}
					var err error
					w.Do(func(tx *world.Tx) {
						err = h.handleCraft(&protocol.CraftRecipeStackRequestAction{RecipeNetworkID: 1, NumberOfCrafts: 2}, s, tx)
					})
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

func TestHandleCraft_ValidatesLiveWorkbench(t *testing.T) {
	w := world.Config{Synchronous: true}.New()
	t.Cleanup(func() { _ = w.Close() })
	pos := cube.Pos{0, 64, 0}
	input, output := item.NewStack(item.Apple{}, 1), item.NewStack(item.Stick{}, 1)
	for _, tc := range []struct {
		name   string
		action protocol.StackRequestAction
	}{
		{"manual", &protocol.CraftRecipeStackRequestAction{RecipeNetworkID: 1, NumberOfCrafts: 1}},
		{"automatic", &protocol.AutoCraftRecipeStackRequestAction{RecipeNetworkID: 1, NumberOfCrafts: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &Session{ui: inventory.New(54, nil), inv: inventory.New(36, nil), packets: make(chan packet.Packet, 4), recipes: map[uint32]recipe.Recipe{
				1: recipe.NewShapeless([]recipe.Item{input}, output, "crafting_table"),
			}}
			h := &ItemStackRequestHandler{changes: make(map[byte]map[byte]changeInfo), responseChanges: make(map[int32]map[*inventory.Inventory]map[byte]responseChange)}
			request := protocol.ItemStackRequest{RequestID: -1, Actions: []protocol.StackRequestAction{tc.action}}
			task := w.Do(func(tx *world.Tx) {
				tx.SetBlock(pos, block.CraftingTable{}, nil)
				s.OpenBlockContainer(pos, tx)
				_ = s.ui.SetItem(CraftingGridLargeOffset, input)
				if err := h.handleRequest(request, s, tx, nil); err != nil {
					t.Fatalf("craft at live workbench: %v", err)
				}
				result, _ := s.ui.Item(CraftingResult)
				if result.Empty() {
					t.Fatal("craft at live workbench produced no result")
				}
				_ = s.ui.SetItem(CraftingResult, item.Stack{})
				_ = s.ui.SetItem(CraftingGridLargeOffset, input)
				before := s.ui.Slots()
				tx.SetBlock(pos, block.Stone{}, nil)
				if err := h.handleRequest(request, s, tx, nil); err == nil {
					t.Error("craft succeeded after the workbench was replaced")
				}
				if !reflect.DeepEqual(before, s.ui.Slots()) {
					t.Error("craft changed the UI after the workbench was replaced")
				}
			})
			if err := task.Wait(t.Context()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWorkstationResults(t *testing.T) {
	sword := item.NewStack(item.Sword{Tier: item.ToolTierDiamond}, 1).Damage(10)
	diamonds := item.NewStack(item.Diamond{}, 3)
	repaired, left, cost, err := AnvilResult(sword, diamonds, []string{"Keep"}, 0)
	if err != nil || cost != 2 || left.Count() != 2 || repaired.CustomName() != "Keep" || repaired.Durability() != sword.MaxDurability() {
		t.Fatalf("anvil = %v, remaining %v, cost %d, error %v", repaired, left, cost, err)
	}
	for _, index := range []int32{-1, 1} {
		if _, _, _, err := AnvilResult(sword, item.Stack{}, []string{"Keep"}, index); err == nil {
			t.Fatalf("accepted invalid name index %d", index)
		}
	}
	for _, index := range []int32{-2, 99} {
		if _, _, _, err := AnvilResult(sword, diamonds, nil, index); err == nil {
			t.Errorf("accepted invalid index %d without filter strings", index)
		}
	}
	for _, index := range []int32{-1, 0} {
		if result, _, _, err := AnvilResult(sword, diamonds, nil, index); err != nil || result.Empty() {
			t.Errorf("repair with no filter strings and index %d = %v, error %v", index, result, err)
		}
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

type workstationNamedItem struct {
	item.Apple
	name string
}

func (it *workstationNamedItem) WithName(args ...any) world.Item {
	it.name = fmt.Sprint(args...)
	return it
}

type workstationNamedSword struct {
	item.Sword
	name string
}

func (it *workstationNamedSword) WithName(args ...any) world.Item {
	it.name = fmt.Sprint(args...)
	return it
}

func TestWorkstationAnvilRepairsRenamedPointerItem(t *testing.T) {
	sword := &workstationNamedSword{Sword: item.Sword{Tier: item.ToolTierDiamond}}
	input := item.NewStack(sword, 1).Damage(20)
	result, _, _, err := AnvilResult(input, item.Stack{}, []string{"Keep"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	result = result.Grow(0)
	if got := result.Item().(*workstationNamedSword); got == sword || got.name != "Keep" || sword.name != "" {
		t.Fatalf("rename result = %q, original = %q", got.name, sword.name)
	}
	repaired, remaining, cost, err := AnvilResult(result, input, nil, 0)
	if err != nil || repaired.Durability() != input.MaxDurability() || repaired.CustomName() != "Keep" || !remaining.Empty() || cost != 2 {
		t.Fatalf("repair of renamed item = %v, remaining %v, cost %d, error %v", repaired, remaining, cost, err)
	}
	distinct := item.NewStack(&workstationNamedSword{Sword: sword.Sword}, 1)
	if _, _, _, err := AnvilResult(result, distinct, nil, 0); err == nil {
		t.Fatal("anvil accepted a distinct item with the same encoded type")
	}
	result.Item().(*workstationNamedSword).Tier = item.ToolTierIron
	if _, _, _, err := AnvilResult(result, input, nil, 0); err == nil {
		t.Fatal("anvil accepted an item whose encoded type changed after preview")
	}
}

func TestWorkstationAnvilDetachesItemState(t *testing.T) {
	preview := func(t *testing.T, input item.Stack, name string) item.Stack {
		t.Helper()
		result, _, _, err := AnvilResult(input, item.Stack{}, []string{name}, 0)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	type containerItem interface {
		world.Item
		block.Container
	}
	for _, input := range []containerItem{
		block.NewShulkerBox(), block.NewChest(), block.NewBarrel(), block.NewHopper(),
		block.NewFurnace(cube.North), block.NewBlastFurnace(cube.North), block.NewSmoker(cube.North), block.NewBrewingStand(),
	} {
		name, _ := input.EncodeItem()
		t.Run(name+" contents", func(t *testing.T) {
			original := input.Inventory(nil, cube.Pos{})
			payload := item.NewStack(item.Apple{}, 2).WithLore("contents")
			if err := original.SetItem(1, payload); err != nil {
				t.Fatal(err)
			}
			stack := item.NewStack(input, 1)
			first := preview(t, stack, "First").Item().(containerItem).Inventory(nil, cube.Pos{})
			second := preview(t, stack, "Second").Item().(containerItem).Inventory(nil, cube.Pos{})
			stored, _ := first.Item(1)
			if !stored.Equal(payload) {
				t.Fatalf("preview lost contents: %v", stored)
			}
			stored.Lore()[0] = "edited"
			_ = first.SetItem(1, item.Stack{})
			for _, inv := range []*inventory.Inventory{original, second} {
				got, _ := inv.Item(1)
				if got.Count() != 2 || got.Lore()[0] != "contents" {
					t.Errorf("editing a preview changed another inventory: %v", got)
				}
			}
		})
	}
	t.Run("written book pages", func(t *testing.T) {
		input := item.WrittenBook{Pages: []string{"original"}}
		stack := item.NewStack(input, 1)
		first := preview(t, stack, "First").Item().(item.WrittenBook)
		second := preview(t, stack, "Second").Item().(item.WrittenBook)
		first.Pages[0] = "edited"
		if second.Pages[0] != "original" || input.Pages[0] != "original" {
			t.Fatal("editing a preview changed another book's pages")
		}
	})
	t.Run("pointer receiver rename", func(t *testing.T) {
		input := &workstationNamedItem{name: "original"}
		stack := item.NewStack(input, 1)
		first := preview(t, stack, "First").Item().(*workstationNamedItem)
		second := preview(t, stack, "Second").Item().(*workstationNamedItem)
		if first.name != "First" || second.name != "Second" || input.name != "original" {
			t.Fatalf("names = %q, %q, %q", first.name, second.name, input.name)
		}
	})
}

type workstationSettings struct {
	Enabled *bool
}

func init() {
	gob.Register(workstationSettings{})
}

type lockedWorkstationItem struct {
	item.Apple
	mu sync.Mutex
}

func TestWorkstationRetainsOpaqueState(t *testing.T) {
	original := &lockedWorkstationItem{}
	address := netip.MustParseAddr("192.0.2.1")
	stack := item.NewStack(original, 1).WithValue("address", address)
	original.mu.Lock()
	result, _, _, err := AnvilResult(stack, item.Stack{}, []string{"Renamed"}, 0)
	original.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := result.Value("address"); value != address || !value.(netip.Addr).Is4() {
		t.Errorf("preview changed the address to %v", value)
	}
	got := result.Item().(*lockedWorkstationItem)
	if !got.mu.TryLock() {
		t.Fatal("preview retained a locked mutex")
	}
	got.mu.Unlock()
}

func TestWorkstationPreservesPluginMetadata(t *testing.T) {
	number, enabled := 7, false
	input := item.NewStack(item.Apple{}, 1).
		WithValue("pointer", &number).
		WithValue("settings", workstationSettings{Enabled: &enabled})
	preview := func() item.Stack {
		result, _, _, err := AnvilResult(input, item.Stack{}, []string{"Renamed"}, 0)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	first, second := preview(), preview()
	value, _ := first.Value("pointer")
	if got, ok := value.(*int); !ok || *got != 7 {
		t.Errorf("preview changed the pointer metadata: %T %v", value, value)
	} else {
		*got = 9
	}
	value, _ = first.Value("settings")
	if got, ok := value.(workstationSettings); !ok || got.Enabled == nil || *got.Enabled {
		t.Errorf("preview lost the explicit false setting: %#v", value)
	} else {
		*got.Enabled = true
	}
	value, _ = second.Value("pointer")
	gotNumber, ok := value.(*int)
	if !ok || *gotNumber != 7 || number != 7 {
		t.Errorf("preview changed other stacks' pointer metadata: %v, %v", value, number)
	}
	value, _ = second.Value("settings")
	gotSettings, ok := value.(workstationSettings)
	if !ok || gotSettings.Enabled == nil || *gotSettings.Enabled || enabled {
		t.Errorf("preview changed other stacks' settings: %#v, %v", value, enabled)
	}

	t.Run("mutable map keys", func(t *testing.T) {
		key := &workstationSettings{Enabled: &enabled}
		input = input.WithValue("settingsByKey", map[*workstationSettings]*workstationSettings{key: key})
		first, second := preview(), preview()
		value, _ := first.Value("settingsByKey")
		entries, ok := value.(map[*workstationSettings]*workstationSettings)
		if !ok || len(entries) != 1 {
			t.Fatalf("preview lost the metadata map: %#v", value)
		}
		for gotKey, gotValue := range entries {
			if gotKey != gotValue {
				t.Error("preview lost the alias between the map key and value")
			}
			*gotKey.Enabled = true
		}
		for _, stack := range []item.Stack{input, second} {
			value, _ := stack.Value("settingsByKey")
			for gotKey := range value.(map[*workstationSettings]*workstationSettings) {
				if *gotKey.Enabled {
					t.Error("editing a preview's map key changed another stack")
				}
			}
		}
	})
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
			input = input.WithLore("original").WithValue("payload", []byte{1})
			first, second := tc.preview(t), tc.preview(t)
			if got := first.Lore()[0]; got != "original" {
				t.Errorf("first result lore = %q, want original", got)
			}
			payload, _ := first.Value("payload")
			payload.([]byte)[0] = 2
			for _, stack := range []item.Stack{input, second} {
				if v, _ := stack.Value("payload"); !reflect.DeepEqual(v, []byte{1}) {
					t.Errorf("preview modified another stack's data: %v", v)
				}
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

type mutableTrimTarget struct{ item.Chestplate }

func (target *mutableTrimTarget) WithTrim(trim item.ArmourTrim) world.Item {
	target.Trim = trim
	return target
}

type workstationIndirectTrim struct {
	item.Chestplate
	trim *item.ArmourTrim
}

func (target workstationIndirectTrim) ArmourTrim() item.ArmourTrim { return *target.trim }

func (target workstationIndirectTrim) WithTrim(trim item.ArmourTrim) world.Item {
	*target.trim = trim
	return target
}

type workstationEmbeddedTrim struct{ *item.Chestplate }

func (target *workstationEmbeddedTrim) WithTrim(trim item.ArmourTrim) world.Item {
	target.Trim = trim
	return target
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
	target := &mutableTrimTarget{item.Chestplate{Tier: item.ArmourTierNetherite{}}}
	result, err = SmithingResult(input, material, template, target)
	if got, ok := result.Item().(*mutableTrimTarget); err != nil || !ok || got.Trim != trim || !target.Trim.Zero() {
		t.Errorf("preview changed the recipe: got %v, target %v, err %v", got, target, err)
	}
	result, err = SmithingResult(item.NewStack(item.Chestplate{Tier: item.ArmourTierDiamond{}}, 1), material, template, target)
	if got, ok := result.Item().(*mutableTrimTarget); err != nil || !ok || !got.Trim.Zero() {
		t.Errorf("next player's result inherited a trim: %v, err %v", got, err)
	}
	t.Run("nested trim state", func(t *testing.T) {
		type trimmed interface {
			world.Item
			ArmourTrim() item.ArmourTrim
		}
		for _, upgrade := range []trimmed{
			workstationIndirectTrim{item.Chestplate{Tier: item.ArmourTierNetherite{}}, new(item.ArmourTrim)},
			&workstationEmbeddedTrim{&item.Chestplate{Tier: item.ArmourTierNetherite{}}},
		} {
			result, err := SmithingResult(input, material, template, upgrade)
			got, ok := result.Item().(trimmed)
			if err != nil || !ok || reflect.TypeOf(got) != reflect.TypeOf(upgrade) || got.ArmourTrim() != trim {
				t.Fatalf("trimmed %T upgrade = %v, error %v", upgrade, result, err)
			}
			next, err := SmithingResult(item.NewStack(item.Chestplate{Tier: item.ArmourTierDiamond{}}, 1), material, template, upgrade)
			if err != nil || !upgrade.ArmourTrim().Zero() || !next.Item().(trimmed).ArmourTrim().Zero() {
				t.Errorf("%T upgrade shared trim state with the recipe or another result", upgrade)
			}
		}
	})
	pointerUpgrade := &item.Chestplate{Tier: item.ArmourTierNetherite{}}
	result, err = SmithingResult(input, material, template, pointerUpgrade)
	if trimmed, ok := result.Item().(*item.Chestplate); err != nil || !ok || *trimmed != upgrade || !pointerUpgrade.Trim.Zero() {
		t.Fatalf("pointer upgrade = %v, error %v", result, err)
	}
	upgrade.Trim = item.ArmourTrim{Template: item.TemplateCoast(), Material: item.IronIngot{}}
	result, err = SmithingResult(input, material, template, upgrade)
	if err != nil || result.Item() != upgrade {
		t.Fatalf("upgrade with a recipe-defined trim = %v, error %v", result, err)
	}
	custom := workstationCustomChestplate{Chestplate: item.Chestplate{Tier: item.ArmourTierNetherite{}}}
	result, err = SmithingResult(input, material, template, custom)
	if err != nil || result.Item() != custom || result.CustomName() != "Keep" {
		t.Fatalf("custom upgrade = %v (%T), error %v", result, result.Item(), err)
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

func TestWorkstationSmithingRejectsEmptyOutput(t *testing.T) {
	input := item.NewStack(item.Sword{Tier: item.ToolTierIron}, 1).Damage(40)
	material := item.NewStack(item.NetheriteIngot{}, 1)
	template := item.NewStack(item.SmithingTemplate{Template: item.TemplateNetheriteUpgrade()}, 1)
	upgrade := item.Sword{Tier: item.ToolTierGold}
	result, err := SmithingResult(input, material, template, upgrade)
	if err == nil || !result.Empty() {
		t.Fatalf("smithing broken upgrade = %v, error %v", result, err)
	}
	craft := recipe.NewSmithingTransform(input, material, template, item.NewStack(upgrade, 1), "smithing_table")
	result, err = SmithingResultForRecipe(input, material, template, craft)
	if err == nil || !result.Empty() {
		t.Fatalf("recipe preview of broken upgrade = %v, error %v", result, err)
	}
}

type workstationCustomChestplate struct{ item.Chestplate }

func (workstationCustomChestplate) EncodeItem() (string, int16) { return "test:chestplate", 0 }

func TestWorkstationSmithingRejectsMissingIngredients(t *testing.T) {
	input := item.NewStack(item.Sword{Tier: item.ToolTierDiamond}, 1)
	material := item.NewStack(item.NetheriteIngot{}, 1)
	template := item.NewStack(item.SmithingTemplate{Template: item.TemplateNetheriteUpgrade()}, 1)
	upgrade := item.Sword{Tier: item.ToolTierNetherite}
	for _, tc := range []struct {
		name                      string
		input, material, template item.Stack
	}{
		{name: "missing input", material: material, template: template},
		{name: "missing material", input: input, template: template},
		{name: "missing template", input: input, material: material},
		{name: "missing both ingredients", input: input},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if result, err := SmithingResult(tc.input, tc.material, tc.template, upgrade); err == nil || !result.Empty() {
				t.Fatalf("smithing with %s = %v, error %v", tc.name, result, err)
			}
		})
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
	task := w.Do(func(tx *world.Tx) {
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
			{name: "matched empty addition and template", optionalMaterial: true, missingMaterial: true, ok: true},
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
				craft := recipe.NewSmithingTransform(input, expectedMaterial, tc.expectedTemplate, output, "smithing_table")
				preview, err := SmithingResultForRecipe(input, givenMaterial, tc.givenTemplate, craft)
				if tc.ok && (err != nil || !preview.Equal(output)) || !tc.ok && (err == nil || !preview.Empty()) {
					t.Fatalf("smithing preview = %v, error %v, want success=%t", preview, err, tc.ok)
				}
				s := &Session{ui: inventory.New(54, nil), recipes: map[uint32]recipe.Recipe{1: craft}}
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
				err = h.handleSmithing(&protocol.CraftRecipeStackRequestAction{RecipeNetworkID: 1}, s, tx)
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
	if err := task.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
}

type workstationTestPlayer struct {
	Controllable
	level int
}

func (*workstationTestPlayer) GameMode() world.GameMode   { return world.GameModeSurvival }
func (*workstationTestPlayer) Position() mgl64.Vec3       { return mgl64.Vec3{0.5, 64, 0.5} }
func (p *workstationTestPlayer) ExperienceLevel() int     { return p.level }
func (p *workstationTestPlayer) SetExperienceLevel(n int) { p.level = n }

func TestSession_WorkstationExperienceAndConsumption(t *testing.T) {
	w := world.Config{Synchronous: true}.New()
	t.Cleanup(func() { _ = w.Close() })
	pos := cube.Pos{0, 64, 0}
	player := &workstationTestPlayer{level: 12}
	s := &Session{ui: inventory.New(54, nil), packets: make(chan packet.Packet, 8)}
	h := &ItemStackRequestHandler{changes: make(map[byte]map[byte]changeInfo), responseChanges: make(map[int32]map[*inventory.Inventory]map[byte]responseChange)}
	sword := item.NewStack(item.Sword{Tier: item.ToolTierDiamond}, 1).Damage(10)
	diamonds := item.NewStack(item.Diamond{}, 3)
	task := w.Do(func(tx *world.Tx) {
		tx.SetBlock(pos, block.Anvil{}, nil)
		s.OpenBlockContainer(pos, tx)
		_ = s.ui.SetItem(anvilInputSlot, sword)
		_ = s.ui.SetItem(anvilMaterialSlot, diamonds)
		before := s.ui.Slots()
		action := &protocol.CraftRecipeOptionalStackRequestAction{FilterStringIndex: 99}
		if err := h.handleRequest(protocol.ItemStackRequest{RequestID: -1, Actions: []protocol.StackRequestAction{action}}, s, tx, player); err == nil {
			t.Fatal("anvil accepted an invalid filter index without filter strings")
		}
		if player.level != 12 || !reflect.DeepEqual(before, s.ui.Slots()) {
			t.Fatal("invalid anvil request spent XP or consumed items")
		}
		action = &protocol.CraftRecipeOptionalStackRequestAction{FilterStringIndex: 0}
		if err := h.handleRequest(protocol.ItemStackRequest{RequestID: -1, Actions: []protocol.StackRequestAction{action}, FilterStrings: []string{"Keep"}}, s, tx, player); err != nil {
			t.Fatal(err)
		}
		after := s.ui.Slots()
		repaired := sword.WithDurability(sword.MaxDurability()).WithCustomName("Keep").WithAnvilCost(1)
		if player.level != 10 || !after[anvilInputSlot].Empty() || !after[anvilMaterialSlot].Equal(diamonds.Grow(-1)) || !after[CraftingResult].Equal(repaired) {
			t.Fatalf("anvil handler left level %d, input %v, material %v, and result %v", player.level, after[anvilInputSlot], after[anvilMaterialSlot], after[CraftingResult])
		}
	})
	if err := task.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
	task = w.Do(func(tx *world.Tx) {
		pos := pos.Add(cube.Pos{1, 0, 0})
		tx.SetBlock(pos, block.Grindstone{}, nil)
		s.OpenBlockContainer(pos, tx)
		book := item.NewStack(item.EnchantedBook{}, 1).WithEnchantments(item.NewEnchantment(enchantment.Sharpness, 1))
		_ = s.ui.SetItem(grindstoneSecondInputSlot, book)
		action := &protocol.CraftGrindstoneRecipeStackRequestAction{}
		if err := h.handleRequest(protocol.ItemStackRequest{RequestID: -2, Actions: []protocol.StackRequestAction{action}}, s, tx, player); err != nil {
			t.Fatal(err)
		}
		var xp int
		for e := range tx.Entities() {
			if e, ok := e.(*entity.Ent); ok {
				if orb, ok := e.Behaviour().(*entity.ExperienceOrbBehaviour); ok {
					xp += orb.Experience()
				}
			}
		}
		after := s.ui.Slots()
		if xp != 1 || !after[grindstoneFirstInputSlot].Empty() || !after[grindstoneSecondInputSlot].Empty() || !after[CraftingResult].Equal(item.NewStack(item.Book{}, 1)) {
			t.Fatalf("grindstone handler spawned %d XP and left inputs %v, %v and result %v", xp, after[grindstoneFirstInputSlot], after[grindstoneSecondInputSlot], after[CraftingResult])
		}
	})
	if err := task.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
}
