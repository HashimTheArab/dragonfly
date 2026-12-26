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
	// First, check the recipe and ensure it is valid for the smithing table.
	craft, ok := s.recipes[a.RecipeNetworkID]
	if !ok {
		return fmt.Errorf("recipe with network id %v does not exist", a.RecipeNetworkID)
	}
	if craft.Block() != "smithing_table" {
		return fmt.Errorf("recipe with network id %v is not a smithing table recipe", a.RecipeNetworkID)
	}
	switch craft.(type) {
	case recipe.SmithingTransform, recipe.SmithingTrim:
	default:
		return fmt.Errorf("recipe with network id %v is not a smithing recipe", a.RecipeNetworkID)
	}

	// Check if the input item and material item match what the recipe requires.
	expectedInputs := craft.Input()
	input, _ := h.itemInSlot(protocol.StackRequestSlotInfo{
		Container: protocol.FullContainerName{ContainerID: protocol.ContainerSmithingTableInput},
		Slot:      smithingInputSlot,
	}, s, tx)
	if input.Empty() || !matchingStacks(input, expectedInputs[0]) {
		return fmt.Errorf("input item is not the same as expected input")
	}
	material, _ := h.itemInSlot(protocol.StackRequestSlotInfo{
		Container: protocol.FullContainerName{ContainerID: protocol.ContainerSmithingTableMaterial},
		Slot:      smithingMaterialSlot,
	}, s, tx)
	if !matchingStacks(material, expectedInputs[1]) {
		return fmt.Errorf("material item is not the same as expected material")
	}
	template, _ := h.itemInSlot(protocol.StackRequestSlotInfo{
		Container: protocol.FullContainerName{ContainerID: protocol.ContainerSmithingTableTemplate},
		Slot:      smithingTemplateSlot,
	}, s, tx)
	if !matchingStacks(template, expectedInputs[2]) {
		return fmt.Errorf("template item is not the same as expected template")
	}

	var upgrade world.Item
	if transform, ok := craft.(recipe.SmithingTransform); ok {
		upgrade = transform.Output()[0].Item()
		if upgrade == nil {
			return fmt.Errorf("smithing transform has no output item")
		}
	}
	result, err := smithingResult(input, material, template, upgrade)
	if err != nil {
		return err
	}
	if result.Empty() {
		return fmt.Errorf("smithing output is empty")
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

func smithingResult(input, material, template item.Stack, upgrade world.Item) (item.Stack, error) {
	if input.Empty() || (upgrade == nil && (material.Empty() || template.Empty())) {
		return item.Stack{}, fmt.Errorf("missing smithing ingredient")
	}
	if upgrade != nil {
		type trimmedArmour interface {
			item.Trimmable
			ArmourTrim() item.ArmourTrim
		}
		source, fromArmour := input.Item().(trimmedArmour)
		target, toArmour := upgrade.(trimmedArmour)
		if fromArmour && toArmour && target.ArmourTrim().Zero() {
			if trim := source.ArmourTrim(); !trim.Zero() {
				trimmed := previewTrim(target, trim)
				trimmedType, upgradeType := reflect.TypeOf(trimmed), reflect.TypeOf(upgrade)
				switch {
				case trimmedType == upgradeType:
					upgrade = trimmed
				case trimmedType != nil && reflect.PointerTo(trimmedType) == upgradeType:
					ptr := reflect.New(trimmedType)
					ptr.Elem().Set(reflect.ValueOf(trimmed))
					upgrade = ptr.Interface().(world.Item)
				}
			}
		}
		return input.Preview(upgrade, 1), nil
	}
	var trim item.ArmourTrim
	if t, ok := template.Item().(item.SmithingTemplate); ok {
		trim.Template = t.Template
	} else {
		return item.Stack{}, fmt.Errorf("template item is not a smithing template")
	}
	var ok bool
	if trim.Material, ok = material.Item().(item.ArmourTrimMaterial); !ok {
		return item.Stack{}, fmt.Errorf("material item is not an armour trim material")
	}
	trimmable, ok := input.Item().(item.Trimmable)
	if !ok {
		return item.Stack{}, fmt.Errorf("input item is not trimmable")
	}
	return input.Preview(previewTrim(trimmable, trim), 1), nil
}

// A custom pointer receiver can set the trim in place. Keep the input and the
// recipe output, shared by every player, out of that call.
func previewTrim(target item.Trimmable, trim item.ArmourTrim) world.Item {
	v := reflect.ValueOf(target)
	if v.Kind() == reflect.Pointer {
		detached := reflect.New(v.Type().Elem())
		detached.Elem().Set(v.Elem())
		target = detached.Interface().(item.Trimmable)
	}
	return target.WithTrim(trim)
}
