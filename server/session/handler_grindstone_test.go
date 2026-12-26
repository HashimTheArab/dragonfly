package session

import (
	"testing"

	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/item/enchantment"
	"github.com/df-mc/dragonfly/server/world"
)

type grindstoneMarker struct{ item.EnchantmentType }

func (grindstoneMarker) Curse() bool { return false }

func TestSession_WorkstationGrindstoneItem(t *testing.T) {
	for _, tc := range []struct {
		name      string
		input     world.Item
		want      string
		enchant   item.EnchantmentType
		remaining int
	}{
		{"registered book", item.EnchantedBook{}, "minecraft:book", enchantment.Sharpness, 0},
		{"plugin pointer", &item.EnchantedBook{}, "minecraft:enchanted_book", enchantment.Sharpness, 0},
		{"plugin marker", item.EnchantedBook{}, "minecraft:enchanted_book", grindstoneMarker{enchantment.Sharpness}, 1},
	} {
		input := item.NewStack(tc.input, 1).WithForcedEnchantments(item.NewEnchantment(tc.enchant, 1))
		result := StripPossibleEnchantments(input)
		if name, _ := result.Item().EncodeItem(); name != tc.want || len(result.Enchantments()) != tc.remaining {
			t.Errorf("%s: got %s with %d enchantments", tc.name, name, len(result.Enchantments()))
		}
	}
}
