package item

// TrialKey unlocks a vault. The ominous variant is used in ominous vaults.
type TrialKey struct {
	Ominous bool
}

// EncodeItem ...
func (k TrialKey) EncodeItem() (string, int16) {
	if k.Ominous {
		return "minecraft:ominous_trial_key", 0
	}
	return "minecraft:trial_key", 0
}
