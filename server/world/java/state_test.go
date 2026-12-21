package java

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"testing"

	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
)

// TestResolve preserves Java orientation and supplies declared defaults for omitted properties.
func TestResolve(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	for _, test := range []struct {
		input, name string
		key         string
		value       any
	}{
		{"oak_stairs[half=top,facing=west]", "minecraft:oak_stairs", "upside_down_bit", true},
		{"oak_log[axis=x]", "minecraft:oak_log", "pillar_axis", "x"},
		{"grass", "minecraft:short_grass", "", nil},
		{"grass_block", "minecraft:grass_block", "", nil},
	} {
		state, err := Parse(test.input)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Resolve(world.DefaultBlockRegistry, state)
		if err != nil {
			t.Fatal(err)
		}
		if got.Name != test.name || test.key != "" && got.Properties[test.key] != test.value {
			t.Errorf("%s -> %+v", test.input, got)
		}
	}
	for _, input := range []string{"mod:missing", "oak_stairs[facing=sideways]", "oak_log[typo=x]"} {
		state, err := Parse(input)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = Resolve(world.DefaultBlockRegistry, state); err == nil {
			t.Errorf("accepted unsupported %s", input)
		}
	}
}

// TestResolveColour keeps the colours Bedrock holds in block entities.
func TestResolveColour(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	for _, colour := range item.Colours() {
		for kind, want := range map[string]world.Block{
			"bed":         block.Bed{Colour: colour},
			"banner":      block.Banner{Colour: colour},
			"wall_banner": block.Banner{Colour: colour},
		} {
			state, err := Resolve(world.DefaultBlockRegistry, State{Name: "minecraft:" + colour.String() + "_" + kind})
			if err != nil {
				t.Fatal(err)
			}
			if b, ok := world.ResolveBlockState(world.DefaultBlockRegistry, state); !ok || !world.SamePlacedVariant(want, b) {
				t.Errorf("%v %s resolved to %#v", colour, kind, b)
			}
		}
	}
}

// TestState_Waterlogged reads explicit values, fills in Java defaults and covers blocks that are
// always waterlogged without having the property.
func TestState_Waterlogged(t *testing.T) {
	for input, want := range map[string]bool{
		"oak_fence[waterlogged=true]": true,
		"oak_fence":                   false,
		"conduit":                     true,
		"conduit[waterlogged=false]":  false,
		"kelp[age=3]":                 true,
		"kelp_plant":                  true,
		"seagrass":                    true,
		"tall_seagrass[half=upper]":   true,
		"bubble_column[drag=false]":   true,
		"water":                       false,
		"stone":                       false,
		"mod:missing":                 false,
	} {
		state, err := Parse(input)
		if err != nil {
			t.Fatal(err)
		}
		if got := state.Waterlogged(); got != want {
			t.Errorf("%s waterlogged = %v, want %v", input, got, want)
		}
	}
}

// TestLegacy preserves metadata and rejects unknown extended IDs instead of turning them into air.
func TestLegacy(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	got, err := Legacy(world.DefaultBlockRegistry, 35, 14)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "minecraft:red_wool" {
		t.Fatalf("legacy red wool = %+v", got)
	}
	for _, id := range []uint16{26, 176} {
		if got, err := Legacy(world.DefaultBlockRegistry, id, 0); err != nil || got.BlockEntity != nil {
			t.Fatalf("legacy block %d = %+v, %v, want no made-up colour", id, got, err)
		}
	}
	if _, err := Legacy(world.DefaultBlockRegistry, 256, 0); err == nil {
		t.Fatal("accepted unmapped extended ID")
	}
}

// TestLegacy_ReadsUnsavedMetadataLikeOldJava resolves metadata that worlds never
// saved but schematic tools wrote, the way old Java's getStateFromMeta read it.
func TestLegacy_ReadsUnsavedMetadataLikeOldJava(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	for _, test := range []struct {
		id         uint16
		meta, want uint8
	}{
		{54, 0, 2}, {54, 1, 2}, {54, 9, 3}, {146, 0, 2}, {130, 1, 2},
		{61, 0, 2}, {62, 0, 2}, {65, 0, 2}, {68, 1, 2}, {177, 0, 2}, {177, 11, 5},
		{50, 0, 5}, {50, 6, 5}, {75, 0, 5}, {76, 15, 5},
		{90, 0, 1}, {90, 6, 2},
	} {
		got, err := Legacy(world.DefaultBlockRegistry, test.id, test.meta)
		if err != nil {
			t.Fatalf("%d:%d: %v", test.id, test.meta, err)
		}
		want, err := Legacy(world.DefaultBlockRegistry, test.id, test.want)
		if err != nil {
			t.Fatalf("%d:%d: %v", test.id, test.want, err)
		}
		if got.Name != want.Name || !maps.Equal(got.Properties, want.Properties) {
			t.Errorf("%d:%d = %+v, want %d:%d = %+v", test.id, test.meta, got, test.id, test.want, want)
		}
	}
}

// TestLegacy_MigratesPreFlatteningProperties converts the property syntax the
// legacy table still records for cauldrons and walls.
func TestLegacy_MigratesPreFlatteningProperties(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	for _, test := range []struct {
		id    uint16
		meta  uint8
		name  string
		key   string
		value any
	}{
		{118, 0, "minecraft:cauldron", "fill_level", int32(0)},
		{118, 3, "minecraft:cauldron", "fill_level", int32(6)},
		{139, 0, "minecraft:cobblestone_wall", "wall_connection_type_north", "none"},
		{139, 1, "minecraft:mossy_cobblestone_wall", "wall_connection_type_north", "none"},
	} {
		got, err := Legacy(world.DefaultBlockRegistry, test.id, test.meta)
		if err != nil {
			t.Fatalf("%d:%d: %v", test.id, test.meta, err)
		}
		if got.Name != test.name || got.Properties[test.key] != test.value {
			t.Errorf("%d:%d = %+v, want %s %s=%v", test.id, test.meta, got, test.name, test.key, test.value)
		}
	}
}

// TestLegacy_ResolvesEveryTableEntry guards the whole legacy table: an entry the
// converter cannot resolve aborts a schematic import, so none may exist.
func TestLegacy_ResolvesEveryTableEntry(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	data, err := loadMapping()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range slices.Sorted(maps.Keys(data.Legacy)) {
		var id uint16
		var meta uint8
		if _, err := fmt.Sscanf(key, "%d:%d", &id, &meta); err != nil {
			t.Fatalf("legacy key %q: %v", key, err)
		}
		if _, err := Legacy(world.DefaultBlockRegistry, id, meta); err != nil {
			t.Errorf("%s -> %s: %v", key, data.Legacy[key], err)
		}
	}
}

// TestResolve_FacingMatchesJava checks every numeric facing_direction the table
// produces against the direction its Java state names, so a block that numbers
// its directions differently cannot be read the wrong way round.
func TestResolve_FacingMatchesJava(t *testing.T) {
	data, err := loadMapping()
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for java, bedrock := range data.States {
		javaState, err := Parse(java)
		if err != nil {
			t.Fatal(err)
		}
		want, ok := (world.BlockState{Properties: map[string]any{"minecraft:facing_direction": javaState.Properties["facing"]}}).Facing()
		if !ok {
			continue
		}
		if _, attached := javaState.Properties["face"]; attached {
			continue
		}
		bedrockState, err := Parse(bedrock)
		if err != nil {
			t.Fatal(err)
		}
		index, err := strconv.ParseInt(bedrockState.Properties["facing_direction"], 10, 32)
		if err != nil {
			continue
		}
		got, ok := (world.BlockState{Name: bedrockState.Name, Properties: map[string]any{"facing_direction": int32(index)}}).Facing()
		if !ok || got != want {
			t.Errorf("%s -> %s: Facing() = %v %v, want %v", java, bedrock, got, ok, want)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("the table has no numeric facing_direction states")
	}
}
