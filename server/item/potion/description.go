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
	var clientOnly effect.MetadataType
	switch p {
	case WindCharging():
		clientOnly = effect.WindCharged
	case Weaving():
		clientOnly = effect.Weaving
	case Oozing():
		clientOnly = effect.Oozing
	case Infestation():
		clientOnly = effect.Infested
	}
	if clientOnly != nil {
		return []EffectDescription{{Metadata: clientOnly.Metadata(), Level: 1, Duration: 3 * time.Minute}}
	}
	var descriptions []EffectDescription
	for _, e := range p.Effects() {
		descriptions = append(descriptions, EffectDescription{Metadata: e.Type().Metadata(), Level: e.Level(), Duration: e.Duration()})
	}
	return descriptions
}
