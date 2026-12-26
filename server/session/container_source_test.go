package session

import (
	"slices"
	"testing"

	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/item/inventory"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

func TestSession_InventorySourceValidatesOpenedBlock(t *testing.T) {
	w := world.Config{Synchronous: true}.New()
	t.Cleanup(func() { _ = w.Close() })
	s := &Session{}
	pos := cube.Pos{0, 64, 0}
	opened := inventory.New(27, nil)
	s.openedPos.Store(&pos)
	s.openedWindow.Store(opened)
	if _, ok := s.invByID(protocol.ContainerShulkerBox, nil); ok {
		t.Fatal("source was accepted while no container was open")
	}
	s.containerOpened.Store(true)
	w.Do(func(tx *world.Tx) {
		for _, test := range []struct {
			name  string
			block world.Block
			id    int32
			want  bool
		}{
			{name: "shulker source", block: block.NewShulkerBox(), id: protocol.ContainerShulkerBox, want: true},
			{name: "barrel source on shulker", block: block.NewShulkerBox(), id: protocol.ContainerBarrel},
			{name: "barrel source", block: block.NewBarrel(), id: protocol.ContainerBarrel, want: true},
			{name: "shulker source after replacement", block: block.NewBarrel(), id: protocol.ContainerShulkerBox},
			{name: "generic source", block: block.NewShulkerBox(), id: protocol.ContainerLevelEntity, want: true},
			{name: "specialised source on chest", block: block.NewChest(), id: protocol.ContainerShulkerBox},
			{name: "specialised source on workstation", block: block.Furnace{}, id: protocol.ContainerBarrel},
		} {
			t.Run(test.name, func(t *testing.T) {
				tx.SetBlock(pos, test.block, nil)
				got, ok := s.invByID(test.id, tx)
				if ok != test.want || (ok && got != opened) {
					t.Fatalf("invByID(%d) = %p, %t; want opened=%p, %t", test.id, got, ok, opened, test.want)
				}
			})
		}
	})
}

func TestSession_WorkstationInputBindings(t *testing.T) {
	want := []WorkstationInput{
		{protocol.ContainerCraftingInput, 32},
		{protocol.ContainerCraftingInput, 33},
		{protocol.ContainerCraftingInput, 34},
		{protocol.ContainerCraftingInput, 35},
		{protocol.ContainerCraftingInput, 36},
		{protocol.ContainerCraftingInput, 37},
		{protocol.ContainerCraftingInput, 38},
		{protocol.ContainerCraftingInput, 39},
		{protocol.ContainerCraftingInput, 40},
	}
	if got := WorkstationInputs(protocol.ContainerTypeWorkbench); !slices.Equal(got, want) {
		t.Errorf("workbench inputs = %v, want %v", got, want)
	}
	w := world.Config{Synchronous: true}.New()
	t.Cleanup(func() { _ = w.Close() })
	s := &Session{ui: inventory.New(54, nil)}
	pos := cube.Pos{0, 64, 0}
	s.openedPos.Store(&pos)
	s.containerOpened.Store(true)
	w.Do(func(tx *world.Tx) {
		for _, tc := range []struct {
			block           world.Block
			window          byte
			container, slot byte
		}{
			{block.Anvil{}, protocol.ContainerTypeAnvil, protocol.ContainerAnvilInput, 1},
			{block.Loom{}, protocol.ContainerTypeLoom, protocol.ContainerLoomInput, 9},
			{block.Beacon{}, protocol.ContainerTypeBeacon, protocol.ContainerBeaconPayment, 27},
			{block.Grindstone{}, protocol.ContainerTypeGrindstone, protocol.ContainerGrindstoneAdditional, 17},
			{block.Stonecutter{}, protocol.ContainerTypeStonecutter, protocol.ContainerStonecutterInput, 3},
			{block.EnchantingTable{}, protocol.ContainerTypeEnchantment, protocol.ContainerEnchantingInput, 14},
			{block.SmithingTable{}, protocol.ContainerTypeSmithingTable, protocol.ContainerSmithingTableInput, 51},
		} {
			tx.SetBlock(pos, tc.block, nil)
			if !slices.Contains(WorkstationInputs(tc.window), WorkstationInput{tc.container, tc.slot}) {
				t.Fatalf("no binding for %T slot %d", tc.block, tc.slot)
			}
			if inv, ok := s.invByID(int32(tc.container), tx); !ok || inv != s.ui {
				t.Fatalf("%T did not use UI inventory", tc.block)
			}
			tx.SetBlock(pos, block.Stone{}, nil)
			if _, ok := s.invByID(int32(tc.container), tx); ok {
				t.Fatal("accepted workstation input after block replacement")
			}
		}
	})
}
