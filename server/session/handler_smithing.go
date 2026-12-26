package session

import (
	"fmt"
	"reflect"

	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/item/recipe"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

const (
	// smithingInputSlot is the slot index of the input item in the smithing table.
	smithingInputSlot = 0x33
	// smithingMaterialSlot is the slot index of the material in the smithing table.
	smithingMaterialSlot = 0x34
	// smithingTemplateSlot is the slot index of the template item in the smithing table.
	smithingTemplateSlot = 0x35
)

// handleSmithing handles a CraftRecipe stack request action made using a smithing table.
func (h *ItemStackRequestHandler) handleSmithing(a *protocol.CraftRecipeStackRequestAction, s *Session, tx *world.Tx) error {
	craft, ok := s.recipes[a.RecipeNetworkID]
	if !ok {
		return fmt.Errorf("recipe with network id %v does not exist", a.RecipeNetworkID)
	}
	input, _ := h.itemInSlot(protocol.StackRequestSlotInfo{
		Container: protocol.FullContainerName{ContainerID: protocol.ContainerSmithingTableInput},
		Slot:      smithingInputSlot,
	}, s, tx)
	material, _ := h.itemInSlot(protocol.StackRequestSlotInfo{
		Container: protocol.FullContainerName{ContainerID: protocol.ContainerSmithingTableMaterial},
		Slot:      smithingMaterialSlot,
	}, s, tx)
	template, _ := h.itemInSlot(protocol.StackRequestSlotInfo{
		Container: protocol.FullContainerName{ContainerID: protocol.ContainerSmithingTableTemplate},
		Slot:      smithingTemplateSlot,
	}, s, tx)
	result, err := SmithingResultForRecipe(input, material, template, craft)
	if err != nil {
		return err
	}
	h.setItemInSlot(protocol.StackRequestSlotInfo{
		Container: protocol.FullContainerName{ContainerID: protocol.ContainerSmithingTableInput},
		Slot:      smithingInputSlot,
	}, input.Grow(-1), s, tx)
	h.setItemInSlot(protocol.StackRequestSlotInfo{
		Container: protocol.FullContainerName{ContainerID: protocol.ContainerSmithingTableMaterial},
		Slot:      smithingMaterialSlot,
	}, material.Grow(-1), s, tx)
	h.setItemInSlot(protocol.StackRequestSlotInfo{
		Container: protocol.FullContainerName{ContainerID: protocol.ContainerSmithingTableTemplate},
		Slot:      smithingTemplateSlot,
	}, template.Grow(-1), s, tx)

	return h.createResults(s, tx, result)
}

// SmithingResult applies a matched upgrade or, with a nil upgrade, the template's trim to one input item.
// All three ingredients are required.
func SmithingResult(input, material, template item.Stack, upgrade world.Item) (item.Stack, error) {
	if material.Empty() || template.Empty() {
		return item.Stack{}, fmt.Errorf("missing smithing ingredient")
	}
	return smithingResult(input, material, template, upgrade)
}

// SmithingResultForRecipe matches the inputs and returns the output for the given
// smithing recipe. A transform can specify an empty template or addition slot.
func SmithingResultForRecipe(input, material, template item.Stack, craft recipe.Recipe) (item.Stack, error) {
	var upgrade world.Item
	switch craft := craft.(type) {
	case recipe.SmithingTransform:
		output := craft.Output()
		if len(output) != 1 || output[0].Empty() {
			return item.Stack{}, fmt.Errorf("smithing transform has no output item")
		}
		upgrade = output[0].Item()
	case recipe.SmithingTrim:
	default:
		return item.Stack{}, fmt.Errorf("not a smithing recipe")
	}
	expected := craft.Input()
	if craft.Block() != "smithing_table" || len(expected) != 3 {
		return item.Stack{}, fmt.Errorf("invalid smithing recipe")
	}
	for slot, stack := range [...]item.Stack{input, material, template} {
		if match, _ := recipe.MatchingStacks(stack, expected[slot]); !match {
			return item.Stack{}, fmt.Errorf("smithing input at index %d does not match recipe", slot)
		}
	}
	return smithingResult(input, material, template, upgrade)
}

func smithingResult(input, material, template item.Stack, upgrade world.Item) (item.Stack, error) {
	if input.Empty() || (upgrade == nil && (material.Empty() || template.Empty())) {
		return item.Stack{}, fmt.Errorf("missing smithing ingredient")
	}
	if upgrade == nil {
		var err error
		upgrade, err = smithingTrim(input, material, template)
		if err != nil {
			return item.Stack{}, err
		}
	} else {
		upgrade = preserveArmourTrim(input.Item(), upgrade)
	}
	if upgrade == nil {
		return item.Stack{}, fmt.Errorf("smithing output is empty")
	}
	result := input.Preview(upgrade, 1)
	if result.Empty() {
		return item.Stack{}, fmt.Errorf("smithing output is empty")
	}
	return result, nil
}

func preserveArmourTrim(input, upgrade world.Item) world.Item {
	type trimmedArmour interface {
		item.Trimmable
		ArmourTrim() item.ArmourTrim
	}
	source, fromArmour := input.(trimmedArmour)
	target, toArmour := upgrade.(trimmedArmour)
	if !fromArmour || !toArmour || !target.ArmourTrim().Zero() {
		return upgrade
	}
	trim := source.ArmourTrim()
	if trim.Zero() {
		return upgrade
	}
	trimmed := item.CloneForPreview(upgrade).(item.Trimmable).WithTrim(trim)
	trimmedType, upgradeType := reflect.TypeOf(trimmed), reflect.TypeOf(upgrade)
	switch {
	case trimmedType == upgradeType:
		return trimmed
	case trimmedType != nil && reflect.PointerTo(trimmedType) == upgradeType:
		ptr := reflect.New(trimmedType)
		ptr.Elem().Set(reflect.ValueOf(trimmed))
		return ptr.Interface().(world.Item)
	default:
		return upgrade
	}
}

func smithingTrim(input, material, template item.Stack) (world.Item, error) {
	var trim item.ArmourTrim
	if t, ok := template.Item().(item.SmithingTemplate); ok {
		trim.Template = t.Template
	} else {
		return nil, fmt.Errorf("template item is not a smithing template")
	}
	var ok bool
	if trim.Material, ok = material.Item().(item.ArmourTrimMaterial); !ok {
		return nil, fmt.Errorf("material item is not an armour trim material")
	}
	trimmable, ok := item.CloneForPreview(input.Item()).(item.Trimmable)
	if !ok {
		return nil, fmt.Errorf("input item is not trimmable")
	}
	return trimmable.WithTrim(trim), nil
}
