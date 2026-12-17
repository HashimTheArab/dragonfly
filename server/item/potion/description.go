package potion

import (
	"time"

	"github.com/df-mc/dragonfly/server/entity/effect"
)

// LingeringDurationDivisor is how many times shorter a lasting effect is when
// it comes from a lingering potion's cloud instead of a drunk potion.
const LingeringDurationDivisor = 4

// EffectDescription describes an effect a potion gives, whether or not the
// effect has server-side behaviour.
type EffectDescription struct {
	effect.Metadata
	// Level is the level of the effect, starting at 1.
	Level int
	// Duration is how long the effect lasts. It is 0 for instant effects.
	Duration time.Duration
}

// EffectDescriptions describes the effects given by drinking the potion.
func (p Potion) EffectDescriptions() []EffectDescription {
	if typ, duration := p.unimplementedEffect(); typ != nil {
		return []EffectDescription{{Metadata: typ.Metadata(), Level: 1, Duration: duration}}
	}
	var descriptions []EffectDescription
	for _, e := range p.Effects() {
		descriptions = append(descriptions, EffectDescription{Metadata: e.Type().Metadata(), Level: e.Level(), Duration: e.Duration()})
	}
	return descriptions
}

// HasUnimplementedEffects reports whether the potion's effects lack server behaviour.
func (p Potion) HasUnimplementedEffects() bool {
	typ, _ := p.unimplementedEffect()
	return typ != nil
}

func (p Potion) unimplementedEffect() (effect.MetadataType, time.Duration) {
	switch p {
	case WindCharging():
		return effect.WindCharged, 3 * time.Minute
	case Weaving():
		return effect.Weaving, 3 * time.Minute
	case Oozing():
		return effect.Oozing, 3 * time.Minute
	case Infestation():
		return effect.Infested, 3 * time.Minute
	case Freezing():
		return effect.Freezing, 45 * time.Second
	case LongFreezing():
		return effect.Freezing, 90 * time.Second
	}
	return nil, 0
}
