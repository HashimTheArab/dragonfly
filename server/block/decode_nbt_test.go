package block_test

import (
	"reflect"
	"testing"

	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/entity/effect"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
)

func TestDecodeNBT_IgnoresInvalidValues(t *testing.T) {
	for _, test := range []struct {
		name string
		got  func() any
		want any
	}{
		{
			name: "missing skull type keeps the item variant",
			got:  func() any { return block.Skull{Type: block.CreeperHead()}.DecodeNBT(nil).(block.Skull).Type },
			want: block.CreeperHead(),
		},
		{
			name: "explicit legacy skeleton skull overrides the item variant",
			got: func() any {
				return block.Skull{Type: block.CreeperHead()}.DecodeNBT(map[string]any{"SkullType": uint8(0)}).(block.Skull).Type
			},
			want: block.SkeletonSkull(),
		},
		{
			name: "bed colour",
			got:  func() any { return block.Bed{}.DecodeNBT(map[string]any{"color": uint8(3)}) },
			want: block.Bed{Colour: item.ColourLightBlue()},
		},
		{
			name: "bed colour out of range",
			got:  func() any { return block.Bed{}.DecodeNBT(map[string]any{"color": uint8(16)}) },
			want: block.Bed{},
		},
		{
			name: "bed colour out of range keeps item colour",
			got: func() any {
				return block.Bed{Colour: item.ColourBlue()}.DecodeNBT(map[string]any{"color": uint8(17)})
			},
			want: block.Bed{Colour: item.ColourBlue()},
		},
		{
			name: "missing bed colour keeps item colour",
			got:  func() any { return block.Bed{Colour: item.ColourBlue()}.DecodeNBT(map[string]any{}) },
			want: block.Bed{Colour: item.ColourBlue()},
		},
		{
			name: "banner colour out of range",
			got:  func() any { return block.Banner{}.DecodeNBT(map[string]any{"Base": int32(16)}) },
			want: block.Banner{},
		},
		{
			name: "beacon lasting effects",
			got: func() any {
				return block.Beacon{}.DecodeNBT(map[string]any{"Primary": int32(1), "Secondary": int32(1)})
			},
			want: block.Beacon{Primary: effect.Speed, Secondary: effect.Speed},
		},
		{
			name: "beacon instant effects",
			got: func() any {
				return block.Beacon{}.DecodeNBT(map[string]any{"Primary": int32(6), "Secondary": int32(7)})
			},
			want: block.Beacon{},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := test.got(); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("DecodeNBT() = %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestRecordsVariant(t *testing.T) {
	for _, test := range []struct {
		name  string
		block world.BlockEntityVariant
		data  map[string]any
		want  bool
	}{
		{"white bed", block.Bed{}, block.Bed{}.VariantNBT(), true},
		{"bed without a colour", block.Bed{}, map[string]any{"id": "Bed"}, false},
		{"bed colour out of range", block.Bed{}, map[string]any{"color": uint8(16)}, false},
		{"white banner", block.Banner{}, block.Banner{}.VariantNBT(), true},
		{"banner without a base", block.Banner{}, map[string]any{"id": "Banner", "Type": int32(0)}, false},
		{"banner base out of range", block.Banner{}, map[string]any{"Base": int32(-1)}, false},
	} {
		if got := test.block.RecordsVariant(test.data); got != test.want {
			t.Errorf("%s: RecordsVariant = %v, want %v", test.name, got, test.want)
		}
	}
}
