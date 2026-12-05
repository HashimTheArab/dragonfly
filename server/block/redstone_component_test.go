package block

import (
	"testing"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/world"
)

func TestBlock_FreshBlockActorsEncodeTheirID(t *testing.T) {
	world.DefaultBlockRegistry.Finalize()
	failed := make(map[string]bool)
	for _, b := range world.DefaultBlockRegistry.Blocks() {
		nbter, ok := b.(world.NBTer)
		if !ok {
			continue
		}
		actor, ok := b.(world.BlockActor)
		if !ok {
			continue
		}
		if got, _ := nbter.EncodeNBT()["id"].(string); got != actor.BlockActorID() && !failed[actor.BlockActorID()] {
			failed[actor.BlockActorID()] = true
			t.Errorf("%T fresh EncodeNBT id = %q, want %q", b, got, actor.BlockActorID())
		}
	}
}

func TestBlock_RedstoneActorItemsStackAfterSaving(t *testing.T) {
	for _, it := range []world.Item{Dispenser{}, Dropper{}, Piston{}, Piston{Sticky: true}, Comparator{}} {
		fresh := item.NewStack(it, 1)
		saved := item.ReadNBT(item.WriteNBT(fresh, true), nil)
		if !fresh.Comparable(saved) {
			t.Errorf("%T saved stack does not stack with a fresh one", it)
		}
	}
}

func TestBlock_DiodeBreaksWhenSupportRemoved(t *testing.T) {
	for _, diode := range []world.Block{Repeater{Facing: cube.North}, Comparator{Facing: cube.North}} {
		w := world.Config{Synchronous: true, Entities: redstoneBreakDropTestEntityRegistry()}.New()
		pos := cube.Pos{0, 64, 0}
		support := pos.Side(cube.FaceDown)
		var after world.Block
		runWorld(w, func(tx *world.Tx) {
			tx.SetBlock(support, Stone{}, nil)
			tx.SetBlock(pos, diode, nil)
			tx.SetBlock(support, nil, nil)
		})
		w.AdvanceTick()
		runWorld(w, func(tx *world.Tx) { after = tx.Block(pos) })
		_ = w.Close()
		if _, ok := after.(Air); !ok {
			t.Errorf("%T after support removal = %T, want Air", diode, after)
		}
	}
}

func TestBlock_ContainerActorsDropSavedItemsOnBreak(t *testing.T) {
	saved := item.NewStack(Stone{}, 5)
	slot := item.WriteNBT(saved, true)
	slot["Slot"] = byte(0)
	for _, b := range []world.Block{Dispenser{}, Dropper{}} {
		var dropped []item.Stack
		entities := world.EntityRegistryConfig{
			Item: func(opts world.EntitySpawnOpts, it any) *world.EntityHandle {
				dropped = append(dropped, it.(item.Stack))
				return opts.New(redstoneTNTTestEntityType{}, redstoneTNTTestEntityConfig{})
			},
		}.New([]world.EntityType{redstoneTNTTestEntityType{}})
		w := world.Config{Synchronous: true, Entities: entities}.New()
		pos := cube.Pos{0, 64, 0}
		loaded := b.(world.NBTer).DecodeNBT(map[string]any{"Items": []any{slot}}).(world.Block)
		runWorld(w, func(tx *world.Tx) {
			tx.SetBlock(pos, loaded, nil)
			breakBlockNoDrops(tx.Block(pos), pos, tx)
		})
		_ = w.Close()
		if len(dropped) != 1 || !dropped[0].Equal(saved) {
			t.Errorf("%T dropped %v, want %v", b, dropped, saved)
		}
	}
}

func TestBlock_RedstoneBlocksKeepWaterSource(t *testing.T) {
	pos := cube.Pos{0, 64, 0}
	source := Water{Still: true, Depth: 8}
	for _, test := range []struct {
		block world.Block
		keeps bool
	}{
		{block: Piston{}, keeps: true},
		{block: Piston{Sticky: true}, keeps: true},
		{block: Repeater{}, keeps: true},
		{block: Comparator{}, keeps: true},
		{block: Observer{}},
		{block: Dispenser{}},
		{block: Dropper{}},
	} {
		view := newPlacementViewForTest(newPlacementTestSource(world.Overworld, map[cube.Pos]world.Block{pos: source}))
		view.SetBlock(pos, test.block, nil)
		if liquid, ok := view.Liquid(pos); ok != test.keeps || ok && liquid != source {
			t.Errorf("%#v placed in water source keeps %#v, %v; want kept %v", test.block, liquid, ok, test.keeps)
		}
	}
}

func TestBlock_FlowingWaterEntersDiodesOnly(t *testing.T) {
	pos := cube.Pos{0, 64, 0}
	src := pos.Side(cube.FaceWest)
	for _, test := range []struct {
		block world.Block
		fills bool
	}{
		{block: Repeater{}, fills: true},
		{block: Comparator{}, fills: true},
		{block: Piston{}},
	} {
		w := world.Config{Synchronous: true}.New()
		var flowed, filled bool
		runWorld(w, func(tx *world.Tx) {
			tx.SetBlock(pos.Side(cube.FaceDown), Stone{}, nil)
			tx.SetBlock(pos, test.block, nil)
			flowed = flowInto(Water{Still: true, Depth: 8}, src, pos, tx, false)
			_, filled = tx.Liquid(pos)
		})
		_ = w.Close()
		if flowed != test.fills || filled != test.fills {
			t.Errorf("%T reached by flowing water: flowed %v, waterlogged %v; want %v", test.block, flowed, filled, test.fills)
		}
	}
}
