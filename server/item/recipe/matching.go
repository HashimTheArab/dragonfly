package recipe

import "github.com/df-mc/dragonfly/server/item"

// MatchingStacks reports whether has satisfies expected. ok is false when either side is
// not a recipe item type, which a caller decoding recipes from an untrusted source has to
// handle rather than read as a mismatch.
func MatchingStacks(has, expected Item) (match, ok bool) {
	switch has.(type) {
	case item.Stack, ItemTag:
	default:
		return false, false
	}
	switch expected.(type) {
	case item.Stack, ItemTag:
	default:
		return false, false
	}
	hasEmpty, expectedEmpty := ingredientEmpty(has), ingredientEmpty(expected)
	if hasEmpty || expectedEmpty {
		return hasEmpty == expectedEmpty, true
	}
	switch expected := expected.(type) {
	case item.Stack:
		switch has := has.(type) {
		case ItemTag:
			name, _ := expected.Item().EncodeItem()
			return has.Contains(name), true
		case item.Stack:
			_, variants := expected.Value("variants")
			if _, catalog := expected.Item().(catalogItem); !catalog && !variants {
				return has.Comparable(expected), true
			}
			nameOne, metaOne := has.Item().EncodeItem()
			nameTwo, metaTwo := expected.Item().EncodeItem()
			return nameOne == nameTwo && (variants || metaOne == metaTwo && has.NetworkMetadata() == expected.NetworkMetadata()), true
		}
	case ItemTag:
		switch has := has.(type) {
		case item.Stack:
			name, _ := has.Item().EncodeItem()
			return expected.Contains(name), true
		case ItemTag:
			return has.Tag() == expected.Tag(), true
		}
	}
	return false, false
}

func ingredientEmpty(in Item) bool {
	switch in := in.(type) {
	case item.Stack:
		return in.Empty()
	case ItemTag:
		return in.Empty()
	}
	return false
}
