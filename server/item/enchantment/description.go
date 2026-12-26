package enchantment

import (
	"maps"
	"slices"
	"strings"

	"github.com/df-mc/dragonfly/server/item"
)

// Description holds the vanilla facts of an enchantment. It also exists for enchantments that have no behaviour in
// Dragonfly, which are not registered so that enchanting tables never offer them and items never carry them.
type Description struct {
	// ID is the ID under which items store the enchantment.
	ID int
	// Name is the English name of the enchantment, such as "Luck of the Sea".
	Name string
	// MaxLevel is the highest level that the enchantment is found at in vanilla.
	MaxLevel int
	// Tradeable specifies if librarian villagers sell the enchantment on books.
	Tradeable bool
}

// Identifier returns the snake case form of the enchantment's name, such as "luck_of_the_sea".
func (d Description) Identifier() string {
	return strings.ReplaceAll(strings.ToLower(d.Name), " ", "_")
}

// Descriptions returns the Description of every vanilla enchantment, ordered by ID. Registered enchantments describe
// themselves. One that librarians do not sell has a Tradeable method that returns false.
func Descriptions() []Description {
	all := maps.Clone(unregistered)
	for _, t := range item.Enchantments() {
		id, _ := item.EnchantmentID(t)
		d := Description{Name: t.Name(), MaxLevel: t.MaxLevel(), Tradeable: true}
		if tradeable, ok := t.(interface{ Tradeable() bool }); ok {
			d.Tradeable = tradeable.Tradeable()
		}
		all[id] = d
	}
	descriptions := make([]Description, 0, len(all))
	for _, id := range slices.Sorted(maps.Keys(all)) {
		d := all[id]
		d.ID = id
		descriptions = append(descriptions, d)
	}
	return descriptions
}

// unregistered describes, by ID, the enchantments that register.go lists as TODO. An entry must be removed once its
// enchantment is registered.
//
// Names and levels are those of the enchanted books in the vanilla creative inventory. Tradeable follows the
// minecraft:tradeable enchantment tag of Java Edition, whose exceptions https://minecraft.wiki/w/Enchanting lists for
// librarians in general.
var unregistered = map[int]Description{
	10:           {Name: "Smite", MaxLevel: 5, Tradeable: true},
	11:           {Name: "Bane of Arthropods", MaxLevel: 5, Tradeable: true},
	14:           {Name: "Looting", MaxLevel: 3, Tradeable: true},
	23:           {Name: "Luck of the Sea", MaxLevel: 3, Tradeable: true},
	24:           {Name: "Lure", MaxLevel: 3, Tradeable: true},
	25:           {Name: "Frost Walker", MaxLevel: 2, Tradeable: true},
	27:           {Name: "Curse of Binding", MaxLevel: 1, Tradeable: true},
	29:           {Name: "Impaling", MaxLevel: 5, Tradeable: true},
	loyaltyID:    {Name: "Loyalty", MaxLevel: 3, Tradeable: true},
	channelingID: {Name: "Channeling", MaxLevel: 1, Tradeable: true},
	38:           {Name: "Wind Burst", MaxLevel: 3},
	39:           {Name: "Density", MaxLevel: 5, Tradeable: true},
	40:           {Name: "Breach", MaxLevel: 4, Tradeable: true},
	41:           {Name: "Lunge", MaxLevel: 3, Tradeable: true},
}
