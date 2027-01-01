package world

import (
	"fmt"
	"math/bits"
	"slices"
	"sort"
	"strings"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

// traitLookup holds the values of each trait state in the order the client enumerates them.
var traitLookup = map[string][]any{
	"minecraft:facing_direction": {
		"down", "up", "north", "south", "west", "east",
	},
	"minecraft:cardinal_direction": {
		"south", "west", "north", "east",
	},
	"minecraft:vertical_half": {
		"bottom", "top",
	},
	"minecraft:block_face": {
		"down", "up", "north", "south", "west", "east",
	},
	"minecraft:corner": {
		"none", "inner_left", "inner_right", "outer_left", "outer_right",
	},
	"minecraft:sixteen_way_rotation": {
		int32(0), int32(1), int32(2), int32(3), int32(4), int32(5), int32(6), int32(7),
		int32(8), int32(9), int32(10), int32(11), int32(12), int32(13), int32(14), int32(15),
	},
}

// maxCustomBlockMemory bounds the bytes one registry's custom states take, against a hostile palette.
// The client has no such cap; it only warns past 65536 permutations.
const maxCustomBlockMemory = 160 << 20

// customBlockMemory, customBlockPropertyMemory and customBlockStateMemory are about what a registry keeps for
// one custom block, for one of its properties and for one of its states.
const (
	customBlockMemory         = 512
	customBlockPropertyMemory = 144
	customBlockStateMemory    = 208
)

// customBlockStateSpace is a custom block's states laid out in permutation bits as the client lays
// them out: each state takes the bits of its largest value index, the first added the lowest. The
// client keeps only the low 16 bits, so a state reaching past them never leaves its first value.
type customBlockStateSpace struct {
	name   string
	states []customBlockState
	// spare is the bits below 16 that no state keeps; each value of them repeats every state.
	spare uint32
	known bool // the registry already held the block, so only its missing states are added
}

type customBlockState struct {
	name   string
	values []any
	kept   bool // within the low 16 bits
}

func newCustomBlockStateSpace(name string, names []string, values [][]any) (customBlockStateSpace, error) {
	space := customBlockStateSpace{name: name}
	start := uint32(0)
	for i, stateName := range names {
		n := uint32(max(1, bits.Len(uint(len(values[i])-1))))
		// The client's mask, in its 32-bit arithmetic: zero for a state past bit 16, until the
		// shift wraps for a block of more than 32 bits.
		mask := (0xffff << ((16 - n) & 31) & 0xffff) >> ((16 - (start + n)) & 31)
		kept := start+n <= 16
		if !kept && mask != 0 {
			return space, fmt.Errorf("states need %d bits or more, which the client cannot lay out", start+n)
		}
		if start < 16 && !kept {
			space.spare = 16 - start
		}
		start += n
		state := customBlockState{stateName, values[i], kept}
		if !kept {
			// The registry must not hold the values that no permutation takes.
			state.values = []any{values[i][0]}
		}
		// The last of several states past the low 16 bits that share a name replaces the others.
		if j := slices.IndexFunc(space.states, func(s customBlockState) bool { return s.name == stateName && !s.kept }); j >= 0 {
			space.states[j] = state
			continue
		}
		space.states = append(space.states, state)
	}
	return space, nil
}

// memory returns about how many bytes the block and its permutations take in a registry.
func (s customBlockStateSpace) memory() int64 {
	var hashSize int64
	shared := int64(customBlockMemory + len(s.name))
	for _, state := range s.states {
		shared += int64(customBlockPropertyMemory + len(state.name) + 16*len(state.values))
		largest := 4
		for _, value := range state.values {
			if v, ok := value.(string); ok {
				largest = max(largest, len(v))
				shared += int64(16 + len(v))
			}
		}
		// hashProperties joins the values into one string, whose buffer may be twice as long.
		hashSize += 2 * int64(largest)
	}
	count := int64(s.count())
	// Spare bits add runtime IDs, but their repeated properties share a lookup key.
	lookupKeys := count >> s.spare
	return shared + count*customBlockStateMemory + lookupKeys*hashSize
}

// ownPaletteData copies the data retained by the registry. Copy strings as well as enum slots,
// since a short substring from a Go caller can otherwise retain an arbitrarily large allocation.
func (s *customBlockStateSpace) ownPaletteData() {
	s.name = strings.Clone(s.name)
	for i := range s.states {
		state := &s.states[i]
		state.name = strings.Clone(state.name)
		state.values = slices.Clone(state.values)
		for j, value := range state.values {
			if text, ok := value.(string); ok {
				state.values[j] = strings.Clone(text)
			}
		}
	}
}

// count returns how many permutations the client gives the block.
func (s customBlockStateSpace) count() int {
	count := 1 << s.spare
	for _, state := range s.states {
		if state.kept {
			count *= len(state.values)
		}
	}
	return count
}

// properties returns the properties of the state at a permutation index: the first state varies fastest.
func (s customBlockStateSpace) properties(permutation uint16) map[string]any {
	properties := make(map[string]any, len(s.states))
	index := int(permutation)
	for _, state := range s.states {
		value := state.values[0]
		if state.kept {
			value = state.values[index%len(state.values)]
			index /= len(state.values)
		}
		// The first of two states sharing a name holds the value.
		if _, ok := properties[state.name]; !ok {
			properties[state.name] = value
		}
	}
	return properties
}

// NewCustomBlockRegistry returns an independent registry with default block runtime IDs preserved and custom block
// states appended after the default registry.
func NewCustomBlockRegistry(entries []protocol.BlockEntry) (BlockRegistry, error) {
	DefaultBlockRegistry.Finalize()
	registry := DefaultBlockRegistry.Clone()
	if err := AddCustomBlocks(registry, entries); err != nil {
		return nil, err
	}
	return registry, nil
}

// AddCustomBlocks appends custom block states to registry while preserving its existing runtime IDs.
func AddCustomBlocks(registry BlockRegistry, entries []protocol.BlockEntry) error {
	basicRegistry, ok := registry.(*BasicBlockRegistry)
	if !ok {
		return fmt.Errorf("unsupported block registry type %T", registry)
	}
	// The states keep their space, but only need the light rules while they are added.
	type customBlock struct {
		space               *customBlockStateSpace
		emission, dampening customBlockLight
	}
	var blocks []customBlock
	seen := make(map[string]struct{}, len(entries))
	states, memory := int64(0), int64(0)
	lightBudget := maxCustomLightExpressionCost
	for _, entry := range entries {
		if namespace, _, _ := strings.Cut(entry.Name, ":"); namespace == "minecraft" {
			continue
		}
		if _, ok := seen[entry.Name]; ok {
			continue
		}
		seen[entry.Name] = struct{}{}

		propertyNames, propertyValues, err := customBlockPropertySpace(entry)
		if err != nil {
			return fmt.Errorf("custom block %s: %w", entry.Name, err)
		}
		space, err := newCustomBlockStateSpace(entry.Name, propertyNames, propertyValues)
		if err != nil {
			return fmt.Errorf("custom block %s: %w", entry.Name, err)
		}
		states += int64(space.count())
		memory += space.memory()
		if memory > maxCustomBlockMemory {
			// Only the totals are still of use, for the error.
			continue
		}
		space.known = basicRegistry.hasBlock(entry.Name)
		emission := readCustomBlockLight(entry.Properties, "minecraft:light_emission", "emission", 0, space.count(), &lightBudget)
		dampening := readCustomBlockLight(entry.Properties, "minecraft:light_dampening", "lightLevel", 15, space.count(), &lightBudget)
		blocks = append(blocks, customBlock{&space, emission, dampening})
	}

	if memory > maxCustomBlockMemory {
		return fmt.Errorf("%d custom states take about %d MB, over the limit of %d MB", states, memory>>20, maxCustomBlockMemory>>20)
	}

	scratch := make([]byte, 0, 0xff)
	for _, block := range blocks {
		space := block.space
		space.ownPaletteData()
		for permutation := range space.count() {
			properties := space.properties(uint16(permutation))
			minEmission, maxEmission := block.emission.bounds(properties)
			minDampening, maxDampening := block.dampening.bounds(properties)
			light := stateLight{emission: maxEmission, dampening: maxDampening, minimumDampening: minDampening, known: true, uncertain: minEmission != maxEmission}
			scratch = basicRegistry.addCustomBlockState(space, uint16(permutation), properties, light, scratch)
		}
	}
	return nil
}

func customBlockPropertySpace(entry protocol.BlockEntry) ([]string, [][]any, error) {
	var propertyNames []string
	var propertyValues [][]any

	props, err := customBlockMaps(entry.Properties["properties"], "properties")
	if err != nil {
		return nil, nil, err
	}
	for _, v := range props {
		name, ok := v["name"].(string)
		if !ok {
			return nil, nil, fmt.Errorf("expected property name to be string, got %T", v["name"])
		}
		enum, ok := customBlockEnumValues(v["enum"])
		if !ok {
			return nil, nil, fmt.Errorf("expected property %s enum to be a list, got %T", name, v["enum"])
		}
		if len(enum) == 0 {
			return nil, nil, fmt.Errorf("expected property %s enum to contain at least one value", name)
		}
		propertyNames = append(propertyNames, name)
		propertyValues = append(propertyValues, enum)
	}

	// The client adds trait states to the block before its properties.
	var traitNames []string
	var traitValues [][]any
	traits, err := customBlockMaps(entry.Properties["traits"], "traits")
	if err != nil {
		return nil, nil, err
	}
	for _, trait := range traits {
		if trait["name"] == "minecraft:multi_block" {
			values, err := multiBlockPartValues(trait)
			if err != nil {
				return nil, nil, fmt.Errorf("trait minecraft:multi_block: %w", err)
			}
			if values != nil {
				traitNames = append(traitNames, "minecraft:multi_block_part")
				traitValues = append(traitValues, values)
			}
			continue
		}
		enabledStates, ok := trait["enabled_states"].(map[string]any)
		if !ok {
			// minecraft:connection is the one trait whose enabled_states arrives as a
			// TAG_Int bitmask instead of a map; it declares the four directional
			// booleans. Byte values, so chunk-palette lookups match.
			if _, isMask := trait["enabled_states"].(int32); isMask {
				name, nameOK := trait["name"].(string)
				if !nameOK {
					return nil, nil, fmt.Errorf("expected trait name to be string, got %T", trait["name"])
				}
				if name != "minecraft:connection" {
					return nil, nil, fmt.Errorf("unresolved bitmask trait %s", name)
				}
				for _, state := range []string{
					"minecraft:connection_north",
					"minecraft:connection_south",
					"minecraft:connection_west",
					"minecraft:connection_east",
				} {
					traitNames = append(traitNames, state)
					traitValues = append(traitValues, []any{uint8(0), uint8(1)})
				}
				continue
			}
			return nil, nil, fmt.Errorf("expected enabled_states to be map[string]any or int32, got %T", trait["enabled_states"])
		}
		keys := make([]string, 0, len(enabledStates))
		for k := range enabledStates {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			rawEnabled := enabledStates[k]
			if !strings.ContainsRune(k, ':') {
				k = "minecraft:" + k
			}
			enabled, err := customBlockTraitEnabled(rawEnabled)
			if err != nil {
				return nil, nil, fmt.Errorf("trait %s: %w", k, err)
			}
			if !enabled {
				continue
			}
			// The flag adds the cardinal direction too, if its own flag has not.
			if k == "minecraft:corner_and_cardinal_direction" {
				k = "minecraft:corner"
				if cardinal := "minecraft:cardinal_direction"; !slices.Contains(traitNames, cardinal) {
					traitNames = append(traitNames, cardinal)
					traitValues = append(traitValues, traitLookup[cardinal])
				}
			}
			v, ok := traitLookup[k]
			if !ok {
				return nil, nil, fmt.Errorf("unresolved trait %s", k)
			}

			traitNames = append(traitNames, k)
			traitValues = append(traitValues, v)
		}
	}

	return append(traitNames, propertyNames...), append(traitValues, propertyValues...), nil
}

// customBlockEnumValues reads a property enum as a []any. NBT decoders produce typed slices for
// homogeneous lists (Geyser encodes boolean enums as []uint8), so scalar slice types are widened
// element-wise; the element values keep their original type.
func customBlockEnumValues(value any) ([]any, bool) {
	switch value := value.(type) {
	case []any:
		return value, true
	case []uint8:
		return anySlice(value), true
	case []int32:
		return anySlice(value), true
	case []int64:
		return anySlice(value), true
	case []string:
		return anySlice(value), true
	case []float32:
		return anySlice(value), true
	case []float64:
		return anySlice(value), true
	default:
		return nil, false
	}
}

// anySlice widens a typed slice to []any.
func anySlice[T any](values []T) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

func customBlockMaps(value any, field string) ([]map[string]any, error) {
	switch value := value.(type) {
	case nil:
		return nil, nil
	case []map[string]any:
		return value, nil
	case []any:
		values := make([]map[string]any, len(value))
		for i, entry := range value {
			mapped, ok := entry.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("expected %s entry at index %d to be map[string]any, got %T", field, i, entry)
			}
			values[i] = mapped
		}
		return values, nil
	default:
		return nil, fmt.Errorf("expected %s to be a list of maps, got %T", field, value)
	}
}

// multiBlockPartValues returns the values of minecraft:multi_block_part, one per part, or nil if
// the trait does not enable it. The client stores the part as an int and writes a part of 4 or
// more as 0.
func multiBlockPartValues(trait map[string]any) ([]any, error) {
	enabledStates, _ := trait["enabled_states"].(map[string]any)
	// The client reads the flag only as a byte, and any other tag as off.
	if flag, _ := enabledStates["multi_block"].(uint8); flag == 0 {
		return nil, nil
	}
	parts, ok := trait["part_count"].(uint8)
	if !ok || parts == 0 {
		return nil, fmt.Errorf("expected part_count to be a byte above 0, got %v", trait["part_count"])
	}
	values := make([]any, parts)
	for i := range values {
		values[i] = int32(0)
		if i < 4 {
			values[i] = int32(i)
		}
	}
	return values, nil
}

func customBlockTraitEnabled(v any) (bool, error) {
	switch v := v.(type) {
	case bool:
		return v, nil
	case uint8:
		return v != 0, nil
	case int32:
		return v != 0, nil
	default:
		return false, fmt.Errorf("expected enabled flag to be bool, uint8, or int32, got %T", v)
	}
}
