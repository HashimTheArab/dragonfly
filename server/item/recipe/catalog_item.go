package recipe

import (
	"reflect"

	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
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
	active := make(map[catalogReference]bool)
	receiver := cloneCatalogValue(reflect.ValueOf(it), active)
	if !receiver.IsValid() {
		t := reflect.TypeOf(it)
		receiver = reflect.Zero(t)
		if t.Kind() == reflect.Pointer {
			receiver = reflect.New(t.Elem())
		}
	}
	data := n.EncodeNBT()
	cloned := cloneCatalogValue(reflect.ValueOf(data), active)
	if !cloned.IsValid() {
		return nil, false
	}
	copied := cloned.Interface().(map[string]any)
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

type catalogReference struct {
	typ     reflect.Type
	pointer uintptr
	length  int
}

func cloneCatalogValue(v reflect.Value, active map[catalogReference]bool) reflect.Value {
	if hasValueState(v) {
		return v
	}
	switch v.Kind() {
	case reflect.Map, reflect.Slice, reflect.Pointer:
		ref := catalogReference{typ: v.Type(), pointer: v.Pointer()}
		if v.Kind() == reflect.Slice {
			ref.length = v.Len()
		}
		if active[ref] {
			return reflect.Value{}
		}
		active[ref] = true
		defer delete(active, ref)
	}

	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		value := cloneCatalogValue(v.Elem(), active)
		if value.IsValid() {
			copy := reflect.New(v.Type()).Elem()
			if v.Kind() == reflect.Pointer {
				copy.Set(reflect.New(v.Type().Elem()))
				copy.Elem().Set(value)
			} else {
				copy.Set(value)
			}
			return copy
		}
	case reflect.Map:
		if v.Type().Key().Kind() != reflect.String {
			return reflect.Value{}
		}
		copy := reflect.MakeMapWithSize(v.Type(), v.Len())
		for iter := v.MapRange(); iter.Next(); {
			value := cloneCatalogValue(iter.Value(), active)
			if !value.IsValid() {
				return reflect.Value{}
			}
			copy.SetMapIndex(iter.Key(), value)
		}
		return copy
	case reflect.Array, reflect.Slice:
		var copy reflect.Value
		if v.Kind() == reflect.Array {
			copy = reflect.New(v.Type()).Elem()
		} else {
			copy = reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		}
		for i := range v.Len() {
			value := cloneCatalogValue(v.Index(i), active)
			if !value.IsValid() {
				return reflect.Value{}
			}
			copy.Index(i).Set(value)
		}
		return copy
	case reflect.Struct:
		copy := reflect.New(v.Type()).Elem()
		copy.Set(v)
		for i := range v.NumField() {
			field := v.Field(i)
			if hasValueState(field) {
				continue
			}
			if !copy.Field(i).CanSet() {
				return reflect.Value{}
			}
			value := cloneCatalogValue(field, active)
			if !value.IsValid() {
				return reflect.Value{}
			}
			copy.Field(i).Set(value)
		}
		return copy
	}
	return reflect.Value{}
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
