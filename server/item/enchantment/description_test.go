package enchantment

import (
	"slices"
	"testing"

	"github.com/df-mc/dragonfly/server/item"
)

// TestDescriptions checks that every vanilla enchantment is described once, without registering the ones that have no
// behaviour.
func TestDescriptions(t *testing.T) {
	const vanilla = 42
	descriptions := Descriptions()
	if len(descriptions) != vanilla || len(item.Enchantments())+len(unregistered) != vanilla {
		t.Fatalf("got %d descriptions of %d registered and %d unregistered enchantments, want %d", len(descriptions), len(item.Enchantments()), len(unregistered), vanilla)
	}
	identifiers := map[string]bool{}
	var untradeable []string
	for id, d := range descriptions {
		if d.ID != id || d.Name == "" || d.MaxLevel < 1 || identifiers[d.Identifier()] {
			t.Errorf("incomplete or repeated description for enchantment %d: %+v", id, d)
		}
		identifiers[d.Identifier()] = true
		if !d.Tradeable {
			untradeable = append(untradeable, d.Identifier())
		}
	}
	if want := []string{"soul_speed", "swift_sneak", "wind_burst"}; !slices.Equal(untradeable, want) {
		t.Errorf("untradeable enchantments = %v, want %v", untradeable, want)
	}
}
