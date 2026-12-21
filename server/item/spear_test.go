package item_test

import (
	"testing"

	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
)

func TestSpearRegistration(t *testing.T) {
	for _, test := range []struct {
		tier       string
		durability int
	}{
		{"wooden", 60},
		{"stone", 130},
		{"copper", 190},
		{"iron", 250},
		{"golden", 30},
		{"diamond", 1560},
		{"netherite", 2030},
	} {
		t.Run(test.tier, func(t *testing.T) {
			name := "minecraft:" + test.tier + "_spear"
			it, ok := world.ItemByName(name, 0)
			if !ok {
				t.Fatalf("%s is missing from the item registry", name)
			}
			counter, ok := it.(item.MaxCounter)
			if !ok {
				t.Fatalf("%s does not implement item.MaxCounter", name)
			}
			if got := counter.MaxCount(); got != 1 {
				t.Errorf("MaxCount() = %d, want 1", got)
			}
			if got := item.NewStack(it, 1).MaxDurability(); got != test.durability {
				t.Errorf("MaxDurability() = %d, want %d", got, test.durability)
			}
		})
	}
}
