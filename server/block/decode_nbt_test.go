package block_test

import (
	"reflect"
	"testing"

	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/entity/effect"
	"github.com/df-mc/dragonfly/server/item"
)

func TestDecodeNBT_IgnoresInvalidValues(t *testing.T) {
	for _, test := range []struct {
		name string
		got  func() any
		want any
	}{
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
