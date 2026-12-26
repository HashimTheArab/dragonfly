package recipe

import (
	"cmp"
	"math"
	"reflect"
	"runtime"
	"slices"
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

func decodeCatalogItem(it world.Item, data map[string]any) (_ world.Item, ok bool) {
	v := reflect.ValueOf(it)
	value := reflect.Indirect(v)
	if !value.IsValid() {
		return nil, false
	}
	if len(data) == 0 && hasValueState(value) {
		return copyCatalogItem(it), true
	}

	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	decoded, ok := freshCatalogItem(it, data)
	if !ok {
		return nil, false
	}
	if hasValueState(reflect.ValueOf(decoded)) {
		return decoded, true
	}
	// Equal NBT can hide shared state when a decoder looks up nested items in
	// the registry. Compare independent decodes as well as the original item.
	other, ok := freshCatalogItem(it, data)
	if !ok || catalogItemsShareStorage(decoded, it, other) {
		return nil, false
	}
	return decoded, true
}

func freshCatalogItem(it world.Item, data map[string]any) (world.Item, bool) {
	if hasValueState(reflect.Indirect(reflect.ValueOf(it))) {
		it = copyCatalogItem(it)
	} else {
		var ok bool
		it, ok = reconstructCatalogItem(it)
		if !ok {
			return nil, false
		}
	}
	if len(data) == 0 {
		return it, true
	}
	copied := cloneCatalogValue(reflect.ValueOf(data), make(map[catalogReference]bool))
	if !copied.IsValid() {
		return nil, false
	}
	return decodeCatalogNBT(it, copied.Interface().(map[string]any))
}

func copyCatalogItem(it world.Item) world.Item {
	v := reflect.ValueOf(it)
	if v.Kind() != reflect.Pointer {
		return it
	}
	cloned := reflect.New(v.Type().Elem())
	cloned.Elem().Set(v.Elem())
	return cloned.Interface().(world.Item)
}

func reconstructCatalogItem(it world.Item) (world.Item, bool) {
	n, ok := it.(world.NBTer)
	if !ok {
		return nil, false
	}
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

type catalogStorage struct{ start, end uintptr }

// Interned strings share immutable storage even when the string type is named.
func isInternedString(t reflect.Type) bool {
	if t.PkgPath() != "unique" || !strings.HasPrefix(t.Name(), "Handle[") {
		return false
	}
	value, ok := t.MethodByName("Value")
	return ok && value.Type.NumOut() == 1 && value.Type.Out(0).Kind() == reflect.String
}

func catalogItemsShareStorage(decoded, original, other world.Item) bool {
	seen := make(map[catalogReference]bool)
	refs := catalogStorageRanges(reflect.ValueOf(decoded), seen, nil)
	clear(seen)
	others := catalogStorageRanges(reflect.ValueOf(original), seen, nil)
	others = catalogStorageRanges(reflect.ValueOf(other), seen, others)
	runtime.KeepAlive(decoded)
	runtime.KeepAlive(original)
	runtime.KeepAlive(other)

	byStart := func(a, b catalogStorage) int { return cmp.Compare(a.start, b.start) }
	slices.SortFunc(refs, byStart)
	slices.SortFunc(others, byStart)
	for len(refs) != 0 && len(others) != 0 {
		switch {
		case refs[0].end <= others[0].start:
			refs = refs[1:]
		case others[0].end <= refs[0].start:
			others = others[1:]
		default:
			return true
		}
	}
	return false
}

func catalogStorageRanges(v reflect.Value, seen map[catalogReference]bool, out []catalogStorage) []catalogStorage {
	switch v.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Chan, reflect.UnsafePointer:
		ref := catalogReference{typ: v.Type(), pointer: v.Pointer()}
		size := uintptr(1)
		switch v.Kind() {
		case reflect.Pointer:
			size = v.Type().Elem().Size()
		case reflect.Slice:
			ref.length = v.Cap()
			size = uintptr(v.Cap()) * v.Type().Elem().Size()
		}
		if ref.pointer == 0 || size == 0 || seen[ref] {
			return out
		}
		seen[ref] = true
		out = append(out, catalogStorage{ref.pointer, ref.pointer + size})
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		return catalogStorageRanges(v.Elem(), seen, out)
	case reflect.Map:
		for iter := v.MapRange(); iter.Next(); {
			out = catalogStorageRanges(iter.Key(), seen, out)
			out = catalogStorageRanges(iter.Value(), seen, out)
		}
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice {
			v = v.Slice(0, v.Cap())
		}
		for i := range v.Len() {
			out = catalogStorageRanges(v.Index(i), seen, out)
		}
	case reflect.Struct:
		if isInternedString(v.Type()) {
			return out
		}
		for i := range v.NumField() {
			out = catalogStorageRanges(v.Field(i), seen, out)
		}
	}
	return out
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
		if isInternedString(v.Type()) {
			return true
		}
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
