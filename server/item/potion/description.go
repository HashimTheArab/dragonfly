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
	duration := 3 * time.Minute
	switch p {
	case WindCharging():
		clientOnly = effect.WindCharged
	case Weaving():
		clientOnly = effect.Weaving
	case Oozing():
		clientOnly = effect.Oozing
	case Infestation():
		clientOnly = effect.Infested
	case Freezing():
		clientOnly, duration = effect.Freezing, 45*time.Second
	case LongFreezing():
		clientOnly, duration = effect.Freezing, 90*time.Second
	}
	if clientOnly != nil {
		return []EffectDescription{{Metadata: clientOnly.Metadata(), Level: 1, Duration: duration}}
	}
	var descriptions []EffectDescription
	for _, e := range p.Effects() {
		descriptions = append(descriptions, EffectDescription{Metadata: e.Type().Metadata(), Level: e.Level(), Duration: e.Duration()})
	}
	return descriptions
}
