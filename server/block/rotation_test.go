package block

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
)

// unturnableBlocks are the only registered blocks with a state that
// world.RotateBlock refuses to turn: the chalkboard numbers its direction in
// sixteen steps no other block uses, and a jigsaw's rotation is relative to
// its own facing.
var unturnableBlocks = []string{"minecraft:chalkboard", "minecraft:jigsaw"}

func TestRotateBlock_EveryRegisteredState(t *testing.T) {
	registry := world.DefaultBlockRegistry
	registry.Finalize()
	var unturnable []string
	for _, b := range world.Blocks() {
		name, properties := b.EncodeBlock()
		id := registry.BlockRuntimeID(b)
		current := b
		for turn := range 4 {
			turned, ok := world.RotateBlock(registry, current, 1)
			if !ok {
				if !slices.Contains(unturnable, name) {
					unturnable = append(unturnable, name)
				}
				break
			}
			for turns := 1; turns <= 3; turns++ {
				direct, ok := world.RotateBlock(registry, b, turns)
				if !ok {
					t.Fatalf("%s %v turns once but not %d times", name, properties, turns)
				}
				if turns == turn+1 && registry.BlockRuntimeID(direct) != registry.BlockRuntimeID(turned) {
					t.Fatalf("%s %v: %d turns at once differ from %d single turns", name, properties, turns, turns)
				}
			}
			current = turned
		}
		if slices.Contains(unturnable, name) {
			continue
		}
		if registry.BlockRuntimeID(current) != id {
			turnedName, turnedProperties := current.EncodeBlock()
			t.Errorf("%s %v turned four times is %s %v", name, properties, turnedName, turnedProperties)
		}
	}
	slices.Sort(unturnable)
	if !slices.Equal(unturnable, unturnableBlocks) {
		t.Fatalf("blocks that cannot turn are %v, want %v: handle each new one in world.RotateBlock or list it here", unturnable, unturnableBlocks)
	}
}

func TestRotateBlock_TurnsTypedFields(t *testing.T) {
	registry := world.DefaultBlockRegistry
	registry.Finalize()
	blockPackage := reflect.TypeFor[Stairs]().PkgPath()
	for _, b := range world.Blocks() {
		value := reflect.ValueOf(b)
		if value.Kind() != reflect.Struct || value.Type().PkgPath() != blockPackage {
			continue
		}
		turned, ok := world.RotateBlock(registry, b, 1)
		if !ok {
			t.Fatalf("%T %+v does not turn", b, b)
		}
		want := reflect.New(value.Type()).Elem()
		want.Set(value)
		for i := range want.NumField() {
			if turnedField, ok := turnedOnce(value.Field(i)); ok {
				want.Field(i).Set(reflect.ValueOf(turnedField))
			}
			if value.Type().Field(i).Name == "AlongZ" {
				want.Field(i).SetBool(!value.Field(i).Bool())
			}
			if side, ok := sideField(value.Type().Field(i).Name); ok {
				want.FieldByName(side).Set(value.Field(i))
			}
		}
		gotName, gotProperties := turned.EncodeBlock()
		wantName, wantProperties := want.Interface().(world.Block).EncodeBlock()
		if gotName != wantName || !maps.Equal(gotProperties, wantProperties) {
			t.Errorf("%T %+v turned is %s %v, want %s %v", b, b, gotName, gotProperties, wantName, wantProperties)
		}
	}
}

// sideField returns the field a per-side field such as a wall's
// NorthConnection moves to after one clockwise turn.
func sideField(name string) (string, bool) {
	for _, direction := range cube.Directions() {
		side := strings.ToUpper(direction.String()[:1]) + direction.String()[1:]
		if suffix, ok := strings.CutPrefix(name, side); ok {
			turned := direction.RotateRight().String()
			return strings.ToUpper(turned[:1]) + turned[1:] + suffix, true
		}
	}
	return "", false
}

// validDirection reports whether d is one of the four directions. A registry
// entry for a state that ignores a direction, such as a floor skull, may hold
// any value there.
func validDirection(d cube.Direction) bool { return d >= cube.North && d <= cube.East }

// turnedOnce returns a typed facing field turned clockwise once, and false
// for a field that is not a facing. Its block's encoded state, not the field,
// is compared, as a state may ignore a field, such as a wall lever's axis.
func turnedOnce(field reflect.Value) (any, bool) {
	if !field.CanInterface() {
		return nil, false
	}
	switch v := field.Interface().(type) {
	case cube.Direction:
		if !validDirection(v) {
			return nil, false
		}
		return v.RotateRight(), true
	case cube.Face:
		return v.RotateRight(), true
	case cube.Axis:
		if v == cube.Y {
			return v, true
		}
		return v.RotateRight(), true
	case Connections:
		return Connections{north: v.west, east: v.north, south: v.east, west: v.south}, true
	case FireConnections:
		return FireConnections{north: v.west, east: v.north, south: v.east, west: v.south, up: v.up}, true
	case WireConnections:
		return WireConnections{north: v.west, east: v.north, south: v.east, west: v.south}, true
	case Attachment:
		if v.hanging {
			if !validDirection(v.facing) {
				return nil, false
			}
			v.facing = v.facing.RotateRight()
		} else {
			v.o = v.o.RotateRight()
		}
		return v, true
	}
	return nil, false
}

func TestRotateBlock_States(t *testing.T) {
	registry := world.DefaultBlockRegistry
	registry.Finalize()
	for _, test := range []struct {
		name        string
		from, want  world.Block
		turns       int
		unknownFrom map[string]any
		unknownWant map[string]any
		unknownName string
	}{
		{name: "stairs", from: Stairs{Block: Planks{Wood: OakWood()}, Facing: cube.North}, want: Stairs{Block: Planks{Wood: OakWood()}, Facing: cube.East}, turns: 1},
		{name: "stairs counter-clockwise", from: Stairs{Block: Planks{Wood: OakWood()}, Facing: cube.North}, want: Stairs{Block: Planks{Wood: OakWood()}, Facing: cube.West}, turns: -1},
		{name: "trapdoor", from: WoodTrapdoor{Wood: OakWood(), Facing: cube.North}, want: WoodTrapdoor{Wood: OakWood(), Facing: cube.East}, turns: 1},
		{name: "bed", from: Bed{Facing: cube.South, Head: true}, want: Bed{Facing: cube.North, Head: true}, turns: 2},
		{name: "furnace", from: NewFurnace(cube.North), want: NewFurnace(cube.West), turns: 3},
		{name: "log", from: Log{Wood: OakWood(), Axis: cube.X}, want: Log{Wood: OakWood(), Axis: cube.Z}, turns: 1},
		{name: "wall sign", from: Sign{Wood: OakWood(), Attach: WallAttachment(cube.North)}, want: Sign{Wood: OakWood(), Attach: WallAttachment(cube.East)}, turns: 1},
		{name: "standing sign", from: Sign{Wood: OakWood(), Attach: StandingAttachment(0)}, want: Sign{Wood: OakWood(), Attach: StandingAttachment(4)}, turns: 1},
		{name: "vines", from: Vines{NorthDirection: true, WestDirection: true}, want: Vines{EastDirection: true, NorthDirection: true}, turns: 1},
		{name: "wall", from: Wall{Block: Cobblestone{}, NorthConnection: TallWallConnection()}, want: Wall{Block: Cobblestone{}, EastConnection: TallWallConnection()}, turns: 1},
		{
			name: "glow lichen", unknownName: "minecraft:glow_lichen", turns: 1,
			unknownFrom: map[string]any{"multi_face_direction_bits": int32(1 | 0x10)},
			unknownWant: map[string]any{"multi_face_direction_bits": int32(1 | 0x20)},
		},
		{
			name: "curved rail", unknownName: "minecraft:rail", turns: 1,
			unknownFrom: map[string]any{"rail_direction": int32(6)},
			unknownWant: map[string]any{"rail_direction": int32(7)},
		},
		{
			name: "sloped rail", unknownName: "minecraft:rail", turns: 1,
			unknownFrom: map[string]any{"rail_direction": int32(2)},
			unknownWant: map[string]any{"rail_direction": int32(5)},
		},
		{
			name: "mushroom cap corner", unknownName: "minecraft:red_mushroom_block", turns: 1,
			unknownFrom: map[string]any{"huge_mushroom_bits": int32(1)},
			unknownWant: map[string]any{"huge_mushroom_bits": int32(3)},
		},
		{
			name: "mushroom stem", unknownName: "minecraft:mushroom_stem", turns: 1,
			unknownFrom: map[string]any{"huge_mushroom_bits": int32(15)},
			unknownWant: map[string]any{"huge_mushroom_bits": int32(15)},
		},
		{
			name: "floor lever", unknownName: "minecraft:lever", turns: 1,
			unknownFrom: map[string]any{"lever_direction": "down_east_west", "open_bit": false},
			unknownWant: map[string]any{"lever_direction": "down_north_south", "open_bit": false},
		},
		{
			name: "wall lever", unknownName: "minecraft:lever", turns: 1,
			unknownFrom: map[string]any{"lever_direction": "north", "open_bit": true},
			unknownWant: map[string]any{"lever_direction": "east", "open_bit": true},
		},
		{
			name: "crafter", unknownName: "minecraft:crafter", turns: 1,
			unknownFrom: map[string]any{"orientation": "up_north", "crafting": uint8(0), "triggered_bit": uint8(0)},
			unknownWant: map[string]any{"orientation": "up_east", "crafting": uint8(0), "triggered_bit": uint8(0)},
		},
		{
			name: "hanging sign", unknownName: "minecraft:oak_hanging_sign", turns: 1,
			unknownFrom: map[string]any{"facing_direction": int32(2), "ground_sign_direction": int32(3), "attached_bit": false, "hanging": true},
			unknownWant: map[string]any{"facing_direction": int32(5), "ground_sign_direction": int32(7), "attached_bit": false, "hanging": true},
		},
		{
			name: "lightning rod", unknownName: "minecraft:lightning_rod", turns: 3,
			unknownFrom: map[string]any{"facing_direction": int32(3), "powered_bit": uint8(0)},
			unknownWant: map[string]any{"facing_direction": int32(5), "powered_bit": uint8(0)},
		},
		{
			name: "beehive", unknownName: "minecraft:beehive", turns: 1,
			unknownFrom: map[string]any{"direction": int32(0), "honey_level": int32(0)},
			unknownWant: map[string]any{"direction": int32(1), "honey_level": int32(0)},
		},
		{
			name: "chest", unknownName: "minecraft:chest", turns: 1,
			unknownFrom: map[string]any{"minecraft:cardinal_direction": "south"},
			unknownWant: map[string]any{"minecraft:cardinal_direction": "west"},
		},
		{
			name: "torch", unknownName: "minecraft:torch", turns: 1,
			unknownFrom: map[string]any{"torch_facing_direction": "north"},
			unknownWant: map[string]any{"torch_facing_direction": "east"},
		},
		{
			name: "standing torch", unknownName: "minecraft:torch", turns: 1,
			unknownFrom: map[string]any{"torch_facing_direction": "top"},
			unknownWant: map[string]any{"torch_facing_direction": "top"},
		},
		{
			name: "coral wall fan", unknownName: "minecraft:tube_coral_wall_fan", turns: 1,
			unknownFrom: map[string]any{"coral_direction": int32(2)},
			unknownWant: map[string]any{"coral_direction": int32(1)},
		},
		{
			name: "glass pane", unknownName: "minecraft:glass_pane", turns: 1,
			unknownFrom: map[string]any{"minecraft:connection_north": true, "minecraft:connection_east": false, "minecraft:connection_south": false, "minecraft:connection_west": false},
			unknownWant: map[string]any{"minecraft:connection_north": false, "minecraft:connection_east": true, "minecraft:connection_south": false, "minecraft:connection_west": false},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			from, want := test.from, test.want
			if test.unknownName != "" {
				var ok bool
				if from, ok = registry.BlockByName(test.unknownName, test.unknownFrom); !ok {
					t.Fatalf("%s %v is not registered", test.unknownName, test.unknownFrom)
				}
				if want, ok = registry.BlockByName(test.unknownName, test.unknownWant); !ok {
					t.Fatalf("%s %v is not registered", test.unknownName, test.unknownWant)
				}
			}
			got, ok := world.RotateBlock(registry, from, test.turns)
			if !ok {
				t.Fatalf("RotateBlock(%v) refused", from)
			}
			if registry.BlockRuntimeID(got) != registry.BlockRuntimeID(want) {
				gotName, gotProperties := got.EncodeBlock()
				wantName, wantProperties := want.EncodeBlock()
				t.Fatalf("RotateBlock = %s %v, want %s %v", gotName, gotProperties, wantName, wantProperties)
			}
		})
	}
}
