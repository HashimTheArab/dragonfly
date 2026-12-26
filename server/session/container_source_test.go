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
	task := w.Do(func(tx *world.Tx) {
		for _, tc := range []struct {
			block  world.Block
			window byte
			inputs []WorkstationInput
		}{
			{block.Anvil{}, protocol.ContainerTypeAnvil, []WorkstationInput{{protocol.ContainerAnvilInput, 1}, {protocol.ContainerAnvilMaterial, 2}}},
			{block.Loom{}, protocol.ContainerTypeLoom, []WorkstationInput{{protocol.ContainerLoomInput, 9}, {protocol.ContainerLoomDye, 10}, {protocol.ContainerLoomMaterial, 11}}},
			{block.Beacon{}, protocol.ContainerTypeBeacon, []WorkstationInput{{protocol.ContainerBeaconPayment, 27}}},
			{block.Grindstone{}, protocol.ContainerTypeGrindstone, []WorkstationInput{{protocol.ContainerGrindstoneInput, 16}, {protocol.ContainerGrindstoneAdditional, 17}}},
			{block.Stonecutter{}, protocol.ContainerTypeStonecutter, []WorkstationInput{{protocol.ContainerStonecutterInput, 3}}},
			{block.EnchantingTable{}, protocol.ContainerTypeEnchantment, []WorkstationInput{{protocol.ContainerEnchantingInput, 14}, {protocol.ContainerEnchantingMaterial, 15}}},
			{block.SmithingTable{}, protocol.ContainerTypeSmithingTable, []WorkstationInput{{protocol.ContainerSmithingTableInput, 51}, {protocol.ContainerSmithingTableMaterial, 52}, {protocol.ContainerSmithingTableTemplate, 53}}},
		} {
			if got := WorkstationInputs(tc.window); !slices.Equal(got, tc.inputs) {
				t.Fatalf("%T inputs = %v, want %v", tc.block, got, tc.inputs)
			}
			tx.SetBlock(pos, tc.block, nil)
			for _, input := range tc.inputs {
				if inv, ok := s.invByID(int32(input.ContainerID), tx); !ok || inv != s.ui {
					t.Fatalf("%T input %v did not use UI inventory", tc.block, input)
				}
			}
			tx.SetBlock(pos, block.Stone{}, nil)
			for _, input := range tc.inputs {
				if _, ok := s.invByID(int32(input.ContainerID), tx); ok {
					t.Fatalf("accepted %T input %v after block replacement", tc.block, input)
				}
			}
		}
	})
	if err := task.Wait(t.Context()); err != nil {
		t.Fatal(err)
	}
}
