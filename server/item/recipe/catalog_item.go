package recipe

import (
	"reflect"

	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/df-mc/dragonfly/server/world/chunk"
)

func decodeCatalogItem(it world.Item, data map[string]any) (world.Item, bool) {
	v := reflect.ValueOf(it)
	if v.Kind() == reflect.Pointer && v.IsNil() {
		return nil, false
	}
	if len(data) == 0 {
		if v.Kind() == reflect.Pointer {
			if hasValueState(v.Elem()) {
				cloned := reflect.New(v.Type().Elem())
				cloned.Elem().Set(v.Elem())
				return cloned.Interface().(world.Item), true
			}
		} else if hasValueState(v) {
			return it, true
		}
	}
	n, ok := it.(world.NBTer)
	if !ok {
		return nil, false
	}
	if len(data) == 0 {
		data = chunk.CloneBlockEntityData(n.EncodeNBT())
		if data == nil {
			data = map[string]any{}
		}
	}
	decoded, ok := n.DecodeNBT(data).(world.Item)
	v = reflect.ValueOf(decoded)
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
		it, ok := o.item()
		if !ok {
			return item.Stack{}, false
		}
		identity.name, identity.meta = it.EncodeItem()
	}
	stack := item.NewStack(identity, int(o.Count))
	return stack, !stack.Empty()
}
