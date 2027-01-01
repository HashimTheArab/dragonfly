package block

import (
	"maps"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
)

// VaultState represents the stages of a trial chamber vault.
type VaultState uint8

const (
	VaultInactive VaultState = iota
	VaultActive
	VaultUnlocking
	VaultEjecting
)

// Uint8 returns the compact value used to hash this block state.
func (s VaultState) Uint8() uint8 { return uint8(s) }

func (s VaultState) String() string {
	return [...]string{"inactive", "active", "unlocking", "ejecting"}[s]
}

// Vault represents a vault block and its data. Dragonfly does not implement
// unlocking or dispensing loot.
type Vault struct {
	solid
	Facing  cube.Direction
	Ominous bool
	State   VaultState

	data map[string]any
}

// Key returns the key normally used by this variant in a trial chamber.
func (v Vault) Key() item.TrialKey { return item.TrialKey{Ominous: v.Ominous} }

// EncodeBlock ...
func (v Vault) EncodeBlock() (string, map[string]any) {
	return "minecraft:vault", map[string]any{
		"minecraft:cardinal_direction": v.Facing.String(),
		"ominous":                      boolByte(v.Ominous),
		"vault_state":                  v.State.String(),
	}
}

// LightEmissionLevel returns the vanilla light emitted by this vault state.
func (v Vault) LightEmissionLevel() uint8 {
	name, props := v.EncodeBlock()
	emission, _ := world.VanillaBlockLight(name, props)
	return emission
}

// LightDiffusionLevel returns the vanilla light filtering of this vault state.
func (v Vault) LightDiffusionLevel() uint8 {
	name, props := v.EncodeBlock()
	_, dampening := world.VanillaBlockLight(name, props)
	return dampening
}

// BlockActorID returns the vault's Bedrock block actor identifier.
func (Vault) BlockActorID() string { return "Vault" }

// DecodeNBT preserves the vault actor's data.
func (v Vault) DecodeNBT(data map[string]any) any {
	v.data = maps.Clone(data)
	return v
}

// EncodeNBT returns the data the vault was decoded with.
func (v Vault) EncodeNBT() map[string]any { return actorNBT(v.data, v.BlockActorID()) }

// VaultConnectedPlayersKey is the vault actor's list of connected players.
const VaultConnectedPlayersKey = "connected_players"

// VaultConnectedPlayers reads the runtime entity IDs eligible for the vault
// among the players currently near it. The slice is borrowed from data.
func VaultConnectedPlayers(data map[string]any) ([]int64, bool) {
	ids, ok := data[VaultConnectedPlayersKey].([]int64)
	return ids, ok
}

func allVaults() (vaults []world.Block) {
	for _, facing := range cube.Directions() {
		for state := VaultInactive; state <= VaultEjecting; state++ {
			vaults = append(vaults, Vault{Facing: facing, State: state}, Vault{Facing: facing, State: state, Ominous: true})
		}
	}
	return
}
