package block

import (
	"context"
	"testing"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
)

func TestShulkerBoxItemsRegistered(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		wantItemName string
		wantBlock    string
	}{
		{name: "minecraft:undyed_shulker_box", wantItemName: "minecraft:undyed_shulker_box", wantBlock: "minecraft:undyed_shulker_box"},
		{name: "minecraft:white_shulker_box", wantItemName: "minecraft:white_shulker_box", wantBlock: "minecraft:white_shulker_box"},
		{name: "minecraft:light_gray_shulker_box", wantItemName: "minecraft:light_gray_shulker_box", wantBlock: "minecraft:light_gray_shulker_box"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			it, ok := world.ItemByName(tt.name, 0)
			if !ok {
				t.Fatalf("item %q not registered", tt.name)
			}

			var box ShulkerBox
			if v, ok := it.(ShulkerBox); ok {
				box = v
			} else {
				t.Fatalf("item %q resolved to %T, want shulker box item", tt.name, it)
			}

			itemName, _ := it.EncodeItem()
			if itemName != tt.wantItemName {
				t.Fatalf("EncodeItem() = %q, want %q", itemName, tt.wantItemName)
			}
			blockName, _ := box.EncodeBlock()
			if blockName != tt.wantBlock {
				t.Fatalf("EncodeBlock() = %q, want %q", blockName, tt.wantBlock)
			}
		})
	}
}

func TestShulkerBoxNBTRoundTrip(t *testing.T) {
	t.Parallel()

	box := NewShulkerBox()
	box.Colour = item.NewOptionalColour(item.ColourBlue())
	box.CustomName = "stash"
	box.Facing = cube.FaceNorth
	if err := box.inventory.SetItem(0, item.NewStack(item.Bread{}, 3)); err != nil {
		t.Fatalf("set inventory item: %v", err)
	}

	decoded := box.DecodeNBT(box.EncodeNBT()).(ShulkerBox)
	if decoded.Colour != item.NewOptionalColour(item.ColourBlue()) {
		t.Fatalf("decoded colour = %v, want %v", decoded.Colour, item.NewOptionalColour(item.ColourBlue()))
	}
	if decoded.CustomName != "stash" {
		t.Fatalf("decoded custom name = %q, want %q", decoded.CustomName, "stash")
	}
	if decoded.Facing != cube.FaceNorth {
		t.Fatalf("decoded facing = %v, want %v", decoded.Facing, cube.FaceNorth)
	}

	stack, err := decoded.inventory.Item(0)
	if err != nil {
		t.Fatalf("read inventory item: %v", err)
	}
	if stack.Count() != 3 {
		t.Fatalf("decoded count = %d, want 3", stack.Count())
	}
	if stack.Item() == nil {
		t.Fatal("decoded item was nil")
	}
	name, _ := stack.Item().EncodeItem()
	if name != "minecraft:bread" {
		t.Fatalf("decoded item = %q, want %q", name, "minecraft:bread")
	}
}

func TestShulkerBox_ActivateLidClearance(t *testing.T) {
	pos := cube.Pos{3, 64, 3}
	for _, test := range []struct {
		name         string
		facing       cube.Face
		front, below world.Block
		open         bool
	}{
		{"clear", cube.FaceUp, Air{}, nil, true},
		{"glass", cube.FaceUp, Glass{}, nil, false},
		{"stacked", cube.FaceUp, NewShulkerBox(), nil, false},
		{"bottom slab", cube.FaceUp, Slab{Block: Stone{}}, nil, false},
		{"top slab", cube.FaceUp, Slab{Block: Stone{}, Top: true}, nil, true},
		{"side over floor", cube.FaceWest, Air{}, Stone{}, true},
		{"side over fence", cube.FaceWest, Air{}, WoodFence{}, false},
		{"down", cube.FaceDown, Stone{}, nil, false},
		{"down over bottom slab", cube.FaceDown, Slab{Block: Stone{}}, nil, false},
		{"down over top slab", cube.FaceDown, Slab{Block: Stone{}, Top: true}, nil, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := world.Config{Synchronous: true}.New()
			defer w.Close()
			if err := w.Do(func(tx *world.Tx) {
				box := NewShulkerBox()
				box.Facing = test.facing
				front := pos.Side(box.Facing)
				tx.SetBlock(pos, box, nil)
				tx.SetBlock(front, test.front, nil)
				if test.below != nil {
					tx.SetBlock(front.Side(cube.FaceDown), test.below, nil)
				}
				u := &chestActivationUser{}
				if !box.Activate(pos, cube.FaceNorth, tx, u, &item.UseContext{}) || u.opened != test.open {
					t.Fatalf("opened = %v, want %v and use consumed", u.opened, test.open)
				}
			}).Wait(context.Background()); err != nil {
				t.Fatalf("activate shulker box: %v", err)
			}
		})
	}
}

func TestShulkerBox_CanOpenAtKeepsSharedModelBoxes(t *testing.T) {
	pos := cube.Pos{3, 64, 3}
	shared := sharedModel{cube.Box(0, 0, 0, 1, 1, 1)}
	source := sharedModelSource{at: pos.Side(cube.FaceUp), b: sharedModelBlock{model: shared}}
	for range 2 {
		if (ShulkerBox{Facing: cube.FaceUp}).CanOpenAt(pos, source) {
			t.Fatal("shulker box opened into a solid block")
		}
	}
	if want := cube.Box(0, 0, 0, 1, 1, 1); shared[0] != want {
		t.Fatalf("model box = %v, want %v", shared[0], want)
	}
}

// sharedModel is a world.BlockModel that returns the same slice every time.
type sharedModel []cube.BBox

func (m sharedModel) BBox(cube.Pos, world.BlockSource) []cube.BBox        { return m }
func (sharedModel) FaceSolid(cube.Pos, cube.Face, world.BlockSource) bool { return true }

type sharedModelBlock struct {
	Stone
	model sharedModel
}

func (b sharedModelBlock) Model() world.BlockModel { return b.model }

// sharedModelSource is a world.BlockSource holding a single block.
type sharedModelSource struct {
	at cube.Pos
	b  world.Block
}

func (s sharedModelSource) Block(pos cube.Pos) world.Block {
	if pos == s.at {
		return s.b
	}
	return Air{}
}
