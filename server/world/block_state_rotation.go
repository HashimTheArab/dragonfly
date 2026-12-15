package world

import (
	"strings"

	"github.com/df-mc/dragonfly/server/block/cube"
)

// RotateBlock returns the registered block of b's state turned clockwise, seen
// from above, by quarterTurns quarter turns about the Y axis, so a north-facing
// stair becomes an east-facing one after one turn. Only the state turns: like
// BlockByName, a turned block carries no block entity data, such as a chest's
// items or a floor skull's yaw. A caller placing it in a World must turn that
// data where needed and decode it into the result with NBTer.DecodeNBT.
// It reports false when b's state has a property whose turn is unknown, or
// when the turned state is not registered in registry.
func RotateBlock(registry BlockRegistry, b Block, quarterTurns int) (Block, bool) {
	turns := quarterTurns & 3
	if turns == 0 {
		return b, true
	}
	name, properties := b.EncodeBlock()
	turned, ok := rotateProperties(name, properties, turns)
	if !ok {
		return nil, false
	}
	return registry.BlockByName(name, turned)
}

// rotateProperties turns the properties of the block named by turns clockwise
// quarter turns, which must be 1, 2 or 3.
func rotateProperties(name string, properties map[string]any, turns int) (map[string]any, bool) {
	turned := make(map[string]any, len(properties))
	for key, value := range properties {
		if side, ok := sidedProperty(key); ok {
			turned[side.prefix+rotateDirection(side.direction, turns).String()] = value
			continue
		}
		rotate, known := propertyRotations[key]
		if !known {
			return nil, false
		}
		if rotate == nil {
			turned[key] = value
			continue
		}
		value, ok := rotate(name, value, turns)
		if !ok {
			return nil, false
		}
		turned[key] = value
	}
	return turned, true
}

// sideProperty is a property that describes one horizontal side of a block,
// such as a wall's connection towards the north.
type sideProperty struct {
	prefix    string
	direction cube.Direction
}

// sidedPropertyPrefixes name the property families with one property per side.
var sidedPropertyPrefixes = [...]string{"minecraft:connection_", "wall_connection_type_", "redstone_", "pale_moss_carpet_side_"}

// sidedProperty reports the side a per-side property describes.
func sidedProperty(key string) (sideProperty, bool) {
	for _, prefix := range sidedPropertyPrefixes {
		suffix, ok := strings.CutPrefix(key, prefix)
		if !ok {
			continue
		}
		for _, direction := range cube.Directions() {
			if direction.String() == suffix {
				return sideProperty{prefix: prefix, direction: direction}, true
			}
		}
	}
	return sideProperty{}, false
}

// propertyRotations turn each property value by a number of clockwise quarter
// turns. A nil rotation marks a property that does not depend on the block's
// facing. A property missing here makes its state unturnable.
var propertyRotations = map[string]func(name string, value any, turns int) (any, bool){
	"minecraft:cardinal_direction": rotateFaceName,
	"minecraft:facing_direction":   rotateFaceName,
	"minecraft:block_face":         rotateFaceName,
	"torch_facing_direction":       rotateFaceName,
	"orientation":                  rotateFaceNames,
	"lever_direction":              rotateLeverDirection,
	"facing_direction":             rotateFacingDirection,
	"direction":                    rotateLegacyDirection,
	"weirdo_direction":             rotateIndexedDirection(axisPairDirections),
	"coral_direction":              rotateIndexedDirection(coralDirections),
	"pillar_axis":                  rotateAxisName,
	"portal_axis":                  rotateAxisName,
	"coral_fan_direction":          rotateAxisIndex,
	"ground_sign_direction":        rotateGroundSignDirection,
	"rail_direction":               rotateRailDirection,
	"huge_mushroom_bits":           rotateMushroomBits,
	"vine_direction_bits":          rotateDirectionBits(0),
	"multi_face_direction_bits":    rotateDirectionBits(2),

	"active": nil, "age": nil, "age_bit": nil, "attached_bit": nil, "attachment": nil,
	"bamboo_leaf_size": nil, "bamboo_stalk_thickness": nil, "big_dripleaf_head": nil,
	"big_dripleaf_tilt": nil, "bite_counter": nil, "bloom": nil, "books_stored": nil, "bottom": nil,
	"brewing_stand_slot_a_bit": nil, "brewing_stand_slot_b_bit": nil, "brewing_stand_slot_c_bit": nil,
	"brushed_progress": nil, "button_pressed_bit": nil, "can_summon": nil, "candles": nil,
	"cauldron_liquid": nil, "cluster_count": nil, "composter_fill_level": nil, "conditional_bit": nil,
	"covered_bit": nil, "cracked_state": nil, "crafting": nil, "creaking_heart_state": nil,
	"dead_bit": nil, "deprecated": nil, "disarmed_bit": nil, "door_hinge_bit": nil, "drag_down": nil,
	"dripstone_thickness": nil, "end_portal_eye_bit": nil, "explode_bit": nil, "extinguished": nil,
	"fill_level": nil, "growing_plant_age": nil, "growth": nil, "hanging": nil, "head_piece_bit": nil,
	"height": nil, "honey_level": nil, "in_wall_bit": nil, "infiniburn_bit": nil,
	"item_frame_map_bit": nil, "item_frame_photo_bit": nil, "kelp_age": nil, "liquid_depth": nil,
	"lit": nil, "locked": nil, "minecraft:connection_down": nil, "minecraft:connection_up": nil,
	"minecraft:corner": nil, "minecraft:vertical_half": nil, "moisturized_amount": nil, "natural": nil,
	"occupied_bit": nil, "ominous": nil, "open_bit": nil, "output_lit_bit": nil,
	"output_subtract_bit": nil, "persistent_bit": nil, "potent_sulfur_state": nil, "powered_bit": nil,
	"powered_shelf_type": nil, "propagule_stage": nil, "rail_data_bit": nil, "redstone_signal": nil,
	"rehydration_level": nil, "repeater_delay": nil, "respawn_anchor_charge": nil,
	"sculk_sensor_phase": nil, "sea_grass_type": nil, "stability": nil, "stability_check": nil,
	"structure_block_type": nil, "suspended_bit": nil, "tip": nil, "toggle_bit": nil,
	"trial_spawner_state": nil, "triggered_bit": nil, "turtle_egg_count": nil,
	"twisting_vines_age": nil, "update_bit": nil, "upper_block_bit": nil, "upside_down_bit": nil,
	"vault_state": nil, "wall_post_bit": nil, "weeping_vines_age": nil,
}

// rotateDirection turns d clockwise by turns quarter turns.
func rotateDirection(d cube.Direction, turns int) cube.Direction {
	for range turns {
		d = d.RotateRight()
	}
	return d
}

// rotateFace turns a horizontal face clockwise by turns quarter turns and
// leaves up and down as they are.
func rotateFace(f cube.Face, turns int) cube.Face {
	for range turns {
		f = f.RotateRight()
	}
	return f
}

// rotateFaceName turns a face written by name, such as "north". Other values,
// such as a torch's "top", do not depend on the block's facing.
func rotateFaceName(_ string, value any, turns int) (any, bool) {
	name, ok := value.(string)
	if !ok {
		return nil, false
	}
	if face, ok := stateFaceByName(name); ok {
		return rotateFace(face, turns).String(), true
	}
	return name, true
}

// rotateFaceNames turns each face in an underscore-joined pair, such as a
// crafter's "north_up".
func rotateFaceNames(name string, value any, turns int) (any, bool) {
	names, ok := value.(string)
	if !ok {
		return nil, false
	}
	parts := strings.Split(names, "_")
	for i, part := range parts {
		turned, _ := rotateFaceName(name, part, turns)
		parts[i] = turned.(string)
	}
	return strings.Join(parts, "_"), true
}

// rotateLeverDirection turns a lever's direction: a wall face by name, or a
// floor or ceiling lever's axis.
func rotateLeverDirection(name string, value any, turns int) (any, bool) {
	direction, ok := value.(string)
	if !ok {
		return nil, false
	}
	for _, vertical := range [...]string{"down_", "up_"} {
		if axis, ok := strings.CutPrefix(direction, vertical); ok {
			if turns%2 == 0 {
				return direction, true
			}
			switch axis {
			case "east_west":
				return vertical + "north_south", true
			case "north_south":
				return vertical + "east_west", true
			}
			return nil, false
		}
	}
	return rotateFaceName(name, direction, turns)
}

// rotateFacingDirection turns a numbered face. Blocks that number horizontal
// faces the other way round store the opposite face, which turns the same way.
func rotateFacingDirection(_ string, value any, turns int) (any, bool) {
	index, ok := value.(int32)
	if !ok || index < int32(cube.FaceDown) || index > int32(cube.FaceEast) {
		return nil, false
	}
	return int32(rotateFace(cube.Face(index), turns)), true
}

// legacyDirections number direction values from south, clockwise. Blocks that
// number them from north turn the same way.
var legacyDirections = [...]cube.Direction{cube.South, cube.West, cube.North, cube.East}

// axisPairDirections number stairs' and trapdoors' direction values: east,
// west, south, north.
var axisPairDirections = [...]cube.Direction{cube.East, cube.West, cube.South, cube.North}

// coralDirections number a coral wall fan's direction values: west, east,
// north, south.
var coralDirections = [...]cube.Direction{cube.West, cube.East, cube.North, cube.South}

// rotateLegacyDirection turns a direction value, which trapdoors number like
// stairs and every other block from south.
func rotateLegacyDirection(name string, value any, turns int) (any, bool) {
	if strings.HasSuffix(name, "trapdoor") {
		return rotateIndexedDirection(axisPairDirections)(name, value, turns)
	}
	return rotateIndexedDirection(legacyDirections)(name, value, turns)
}

// rotateIndexedDirection turns a direction stored as its index in order.
func rotateIndexedDirection(order [4]cube.Direction) func(string, any, int) (any, bool) {
	return func(_ string, value any, turns int) (any, bool) {
		index, ok := value.(int32)
		if !ok || index < 0 || int(index) >= len(order) {
			return nil, false
		}
		turned := rotateDirection(order[index], turns)
		for i, direction := range order {
			if direction == turned {
				return int32(i), true
			}
		}
		return nil, false
	}
}

// rotateAxisName swaps the "x" and "z" axes on odd turns.
func rotateAxisName(_ string, value any, turns int) (any, bool) {
	axis, ok := value.(string)
	if !ok {
		return nil, false
	}
	if turns%2 == 1 {
		switch axis {
		case "x":
			return "z", true
		case "z":
			return "x", true
		}
	}
	return axis, true
}

// rotateAxisIndex swaps an axis stored as 0 for X and 1 for Z on odd turns.
func rotateAxisIndex(_ string, value any, turns int) (any, bool) {
	index, ok := value.(int32)
	if !ok || index < 0 || index > 1 {
		return nil, false
	}
	if turns%2 == 1 {
		index = 1 - index
	}
	return index, true
}

// rotateGroundSignDirection turns one of sixteen clockwise steps by four per
// quarter turn.
func rotateGroundSignDirection(_ string, value any, turns int) (any, bool) {
	index, ok := value.(int32)
	if !ok || index < 0 || index > 15 {
		return nil, false
	}
	return (index + int32(turns)*4) % 16, true
}

// railTurns gives the rail shape each shape becomes after one clockwise
// quarter turn: straight north-south and east-west, the four slopes and the
// four curves.
var railTurns = [...]int32{1, 0, 5, 4, 2, 3, 7, 8, 9, 6}

// rotateRailDirection turns a rail's shape.
func rotateRailDirection(_ string, value any, turns int) (any, bool) {
	index, ok := value.(int32)
	if !ok || index < 0 || int(index) >= len(railTurns) {
		return nil, false
	}
	for range turns {
		index = railTurns[index]
	}
	return index, true
}

// mushroomTurns gives the huge mushroom block part each part becomes after
// one clockwise quarter turn. Parts 1 to 9 are the cap's north-west to
// south-east cells; the rest do not depend on facing.
var mushroomTurns = [...]int32{0, 3, 6, 9, 2, 5, 8, 1, 4, 7, 10, 11, 12, 13, 14, 15}

// rotateMushroomBits turns a huge mushroom block's part.
func rotateMushroomBits(_ string, value any, turns int) (any, bool) {
	index, ok := value.(int32)
	if !ok || index < 0 || int(index) >= len(mushroomTurns) {
		return nil, false
	}
	for range turns {
		index = mushroomTurns[index]
	}
	return index, true
}

// rotateDirectionBits turns a set of sides stored as bits, the horizontal
// ones from bit first in legacyDirections order.
func rotateDirectionBits(first int) func(string, any, int) (any, bool) {
	horizontal := int32(0b1111) << first
	return func(_ string, value any, turns int) (any, bool) {
		bits, ok := value.(int32)
		if !ok || bits < 0 || bits >= int32(1)<<(first+4) {
			return nil, false
		}
		sides := (bits & horizontal) >> first
		sides = (sides<<turns | sides>>(4-turns)) & 0b1111
		return bits&^horizontal | sides<<first, true
	}
}
