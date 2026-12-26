package recipe

import (
	"math"
	"strconv"
	"strings"

	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
)

func catalogInputByName(name string, meta int16) (world.Item, bool) {
	if _, path, ok := strings.Cut(name, ":"); ok {
		if _, suffix, ok := strings.Cut(path, ":"); ok {
			if suffix != strconv.Itoa(int(meta)) {
				return nil, false
			}
			name = name[:len(name)-len(suffix)-1]
		}
	}
	if meta == math.MaxInt16 {
		return world.ItemByName(name, meta)
	}
	return catalogItemByName(name, meta)
}

func catalogItemByName(name string, meta int16) (world.Item, bool) {
	it, ok := world.ItemByName(name, meta)
	if !ok {
		return nil, false
	}
	actualName, actualMeta := it.EncodeItem()
	return it, actualName == name && actualMeta == meta
}

func decodeCatalogItem(it world.Item, data map[string]any) (world.Item, bool) {
	if len(data) != 0 {
		n, ok := it.(world.NBTer)
		if !ok {
			return nil, false
		}
		it, ok = n.DecodeNBT(data).(world.Item)
		if !ok {
			return nil, false
		}
	}
	name, meta := it.EncodeItem()
	return catalogItem{name, meta}, true
}

type catalogItem struct {
	name string
	meta int16
}

func (i catalogItem) EncodeItem() (string, int16) { return i.name, i.meta }

func (o outputItem) craftingOutputMarker() (item.Stack, bool) {
	identity := catalogItem{o.Name, int16(o.Meta)}
	if _, _, ok := world.ItemRuntimeID(identity); !ok {
		it, ok := o.item(world.ItemByName)
		if !ok {
			return item.Stack{}, false
		}
		identity.name, identity.meta = it.EncodeItem()
	}
	stack := item.NewStack(identity, int(o.Count))
	return stack, !stack.Empty()
}
