package block

import (
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
	"testing"
)

func TestHangingSign_EditTarget(t *testing.T) {
	pos := cube.Pos{1, 70, 2}
	src := newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{pos: Stone{}, pos.Side(cube.FaceEast): Sign{}})
	src.unknown[pos.Side(cube.FaceSouth)] = true
	for _, face := range cube.Faces() {
		target, ok := (HangingSign{}).EditTarget(src, pos, face)
		want := face != cube.FaceUp && face != cube.FaceEast && face != cube.FaceSouth
		if ok != want || ok && target != pos.Side(face) {
			t.Errorf("%v: got %v, %v", face, target, ok)
		}
	}
}

func TestHangingSign_EditData(t *testing.T) {
	sign := Sign{Front: SignText{Text: "Front"}, Back: SignText{Text: "Back"}}
	data := (HangingSign{}).EncodeEdit(sign)
	got := (Sign{}).DecodeNBT(data).(Sign)
	if data["id"] != "HangingSign" || got.Front.Text != "Front" || got.Back.Text != "Back" {
		t.Fatalf("edit = %v", data)
	}
}
