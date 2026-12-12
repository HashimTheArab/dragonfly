package world

import (
	"slices"
	"strings"

	sharedregistry "github.com/cinnabar-mc/protocolgen/generated/data/registry"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

// networkBlocks holds the implementations registered using RegisterNetworkBlock.
var networkBlocks = make(map[stateHash]Block)

// RegisterNetworkBlock registers the implementation of a custom block state that only exists in the palettes of
// servers that advertise it. Registries of those palettes use it for the state. The default registry never holds it,
// as it would shift the runtime IDs of vanilla blocks.
// RegisterNetworkBlock must only be called while the program initialises.
func RegisterNetworkBlock(b Block) {
	name, properties := b.EncodeBlock()
	networkBlocks[stateHash{name: name, properties: hashProperties(properties)}] = b
}

// NewNetworkBlockRegistry builds a finalized registry for a StartGame block palette.
// Vanilla data-driven blocks that need a definition participate only when advertised,
// while built-in vanilla blocks, including data-driven definitions that only add
// components to them, always participate. Advertised custom implementations are
// retained, as are those registered using RegisterNetworkBlock; other custom states
// come from the advertised definitions.
// The returned registry is independent of DefaultBlockRegistry.
func NewNetworkBlockRegistry(entries []protocol.BlockEntry) (BlockRegistry, error) {
	registry := NewBlockRegistry().(*BasicBlockRegistry)
	omitted := make(map[string]struct{}, len(DataDrivenBlocks()))
	for _, block := range DataDrivenBlocks() {
		if sharedregistry.DefinitionOnly(block.Name) {
			omitted[block.Name] = struct{}{}
		}
	}
	for _, block := range registry.blocks {
		name, _ := block.EncodeBlock()
		if !strings.HasPrefix(name, "minecraft:") {
			omitted[name] = struct{}{}
		}
	}
	for _, entry := range entries {
		if _, registered := registry.customBlocks[entry.Name]; registered || strings.HasPrefix(entry.Name, "minecraft:") {
			delete(omitted, entry.Name)
		}
	}
	for name := range omitted {
		delete(registry.blockProperties, name)
		delete(registry.customBlocks, name)
	}
	registry.blocks = slices.DeleteFunc(registry.blocks, func(block Block) bool {
		name, _ := block.EncodeBlock()
		_, skip := omitted[name]
		return skip
	})
	// Custom-state insertion uses this index before finalization rebuilds it.
	clear(registry.stateRuntimeIDs)
	for rid, block := range registry.blocks {
		name, properties := block.EncodeBlock()
		registry.stateRuntimeIDs[stateHash{name: name, properties: hashProperties(properties)}] = uint32(rid)
	}
	if err := AddCustomBlocks(registry, entries); err != nil {
		return nil, err
	}
	for state, block := range networkBlocks {
		if rid, ok := registry.stateRuntimeIDs[state]; ok {
			registry.blocks[rid] = block
		}
	}
	registry.Finalize()
	return registry, nil
}
