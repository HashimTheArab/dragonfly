package recipe

import (
	"reflect"

	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/df-mc/dragonfly/server/world/chunk"
)

func catalogItemByName(name string, meta int16) (world.Item, bool) {
	it, ok := world.ItemByName(name, meta)
	if !ok {
		return nil, false
	}
	actualName, actualMeta := it.EncodeItem()
	return it, actualName == name && actualMeta == meta
}

func decodeCatalogItem(it world.Item, data map[string]any) (world.Item, bool) {
	v := reflect.ValueOf(it)
	value := v
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil, false
		}
		value = v.Elem()
	}
	if !hasValueState(value) {
		var ok bool
		it, ok = reconstructCatalogItem(it)
		if !ok {
			return nil, false
		}
	} else if v.Kind() == reflect.Pointer {
		cloned := reflect.New(value.Type())
		cloned.Elem().Set(value)
		it = cloned.Interface().(world.Item)
	}
	if len(data) == 0 {
		return it, true
	}
	return decodeCatalogNBT(it, data)
}

func reconstructCatalogItem(it world.Item) (_ world.Item, ok bool) {
	n, ok := it.(world.NBTer)
	if !ok {
		return nil, false
	}
	// A decoder may require an initialized receiver. Treat an item that cannot
	// be reconstructed on a fresh receiver as incomplete.
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	t := reflect.TypeOf(it)
	receiver := reflect.Zero(t)
	if t.Kind() == reflect.Pointer {
		receiver = reflect.New(t.Elem())
	}
	data := n.EncodeNBT()
	copied := chunk.CloneBlockEntityData(data)
	if copied == nil {
		copied = map[string]any{}
	}
	decoded, ok := decodeCatalogNBT(receiver.Interface().(world.Item), copied)
	if !ok {
		return nil, false
	}
	restored, ok := decoded.(world.NBTer)
	if !ok || !reflect.DeepEqual(data, restored.EncodeNBT()) {
		return nil, false
	}
	name, meta := it.EncodeItem()
	decodedName, decodedMeta := decoded.EncodeItem()
	return decoded, name == decodedName && meta == decodedMeta
}

func decodeCatalogNBT(it world.Item, data map[string]any) (world.Item, bool) {
	n, ok := it.(world.NBTer)
	if !ok {
		return nil, false
	}
	decoded, ok := n.DecodeNBT(data).(world.Item)
	v := reflect.ValueOf(decoded)
	if !ok || v.Kind() == reflect.Pointer && v.IsNil() {
		return nil, false
	}
	return decoded, true
}

func hasValueState(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			if !hasValueState(v.Field(i)) {
				return false
			}
		}
	case reflect.Array:
		for i := range v.Len() {
			if !hasValueState(v.Index(i)) {
				return false
			}
		}
	case reflect.Interface:
		return v.IsNil() || hasValueState(v.Elem())
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Chan, reflect.Func, reflect.UnsafePointer:
		return v.IsNil()
	}
	return true
}

type craftingOutputIdentity struct {
	name string
	meta int16
}

func (i craftingOutputIdentity) EncodeItem() (string, int16) { return i.name, i.meta }

func (o outputItem) craftingOutputMarker() (item.Stack, bool) {
	identity := craftingOutputIdentity{o.Name, int16(o.Meta)}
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
