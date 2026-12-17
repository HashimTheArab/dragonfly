package item

import (
	"testing"
	"time"

	"github.com/df-mc/dragonfly/server/entity/effect"
	"github.com/df-mc/dragonfly/server/item/potion"
	"github.com/df-mc/dragonfly/server/world"
)

func TestPotion_EffectDescriptionsByBottle(t *testing.T) {
	for _, tc := range []struct {
		bottle string
		meta   int16
		want   potion.EffectDescription
	}{
		{"minecraft:potion", 14, potion.EffectDescription{Metadata: effect.Speed.Metadata(), Level: 1, Duration: 3 * time.Minute}},
		{"minecraft:splash_potion", 22, potion.EffectDescription{Metadata: effect.InstantHealth.Metadata(), Level: 2}},
		{"minecraft:lingering_potion", 14, potion.EffectDescription{Metadata: effect.Speed.Metadata(), Level: 1, Duration: 45 * time.Second}},
		{"minecraft:potion", 43, potion.EffectDescription{Metadata: effect.WindCharged.Metadata(), Level: 1, Duration: 3 * time.Minute}},
		{"minecraft:splash_potion", 44, potion.EffectDescription{Metadata: effect.Weaving.Metadata(), Level: 1, Duration: 3 * time.Minute}},
		{"minecraft:potion", 45, potion.EffectDescription{Metadata: effect.Oozing.Metadata(), Level: 1, Duration: 3 * time.Minute}},
		{"minecraft:lingering_potion", 46, potion.EffectDescription{Metadata: effect.Infested.Metadata(), Level: 1, Duration: 45 * time.Second}},
		{"minecraft:potion", 47, potion.EffectDescription{Metadata: effect.Freezing.Metadata(), Level: 1, Duration: 45 * time.Second}},
		{"minecraft:splash_potion", 48, potion.EffectDescription{Metadata: effect.Freezing.Metadata(), Level: 1, Duration: 90 * time.Second}},
	} {
		it, _ := world.ItemByName(tc.bottle, tc.meta)
		described, ok := it.(interface {
			EffectDescriptions() []potion.EffectDescription
		})
		if !ok {
			t.Fatalf("%s:%d = %T, want a potion", tc.bottle, tc.meta, it)
		}
		if got := described.EffectDescriptions(); len(got) != 1 || got[0] != tc.want {
			t.Errorf("%s:%d effects = %+v, want %+v", tc.bottle, tc.meta, got, tc.want)
		}
	}
}
