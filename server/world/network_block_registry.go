package world

import (
	"slices"
	"strings"

	sharedregistry "github.com/cinnabar-mc/protocolgen/generated/data/registry"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

// NewNetworkBlockRegistry builds a finalized registry for a StartGame block palette.
// Vanilla data-driven blocks that need a definition participate only when advertised,
// while built-in vanilla blocks, including data-driven definitions that only add
// components to them, always participate. Advertised custom implementations are
// retained; other custom states come from the advertised definitions.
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
	registry.Finalize()
	return registry, nil
}
