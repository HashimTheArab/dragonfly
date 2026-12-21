package item

import "github.com/df-mc/dragonfly/server/world"

type Spear struct {
	Tier ToolTier
}

var spearDurabilities = func() map[string]int {
	durabilities := make(map[string]int)
	for _, tier := range ToolTiers() {
		name, _ := (Spear{Tier: tier}).EncodeItem()
		entry, _ := world.VanillaItemEntryByName(name)
		components, _ := entry.Data["components"].(map[string]any)
		durability, _ := components["minecraft:durability"].(map[string]any)
		maxDurability, _ := durability["max_durability"].(int32)
		if maxDurability <= 0 {
			panic("missing vanilla spear durability for " + name)
		}
		durabilities[tier.Name] = int(maxDurability)
	}
	return durabilities
}()

func (Spear) MaxCount() int {
	return 1
}

func (s Spear) DurabilityInfo() DurabilityInfo {
	maxDurability, ok := spearDurabilities[s.Tier.Name]
	if !ok {
		maxDurability = s.Tier.Durability
	}
	return DurabilityInfo{
		MaxDurability:    maxDurability,
		BrokenItem:       simpleItem(Stack{}),
		AttackDurability: 1,
	}
}

func (s Spear) EnchantmentValue() int {
	return s.Tier.EnchantmentValue
}

func (s Spear) RepairableBy(i Stack) bool {
	return toolTierRepairable(s.Tier)(i)
}

func (s Spear) EncodeItem() (name string, meta int16) {
	return "minecraft:" + s.Tier.Name + "_spear", 0
}
