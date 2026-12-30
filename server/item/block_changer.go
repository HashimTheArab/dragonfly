package item

import (
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
)

// BlockChanger is an item that turns a block into another one when used on it,
// such as an axe stripping a log.
type BlockChanger interface {
	UsableOnBlock
	// ChangedBlock returns what b, the block at pos in src, becomes when the
	// item is used on its face, or false if the use leaves it as it is.
	ChangedBlock(src world.BlockSource, pos cube.Pos, face cube.Face, b world.Block) (world.Block, bool)
}

// blockChangeLimit caps the uses BlockChangerFor follows. Waxed oxidised copper
// takes four: one for the wax and one for each stage of oxidation.
const blockChangeLimit = 4

// BlockChangers returns one item of every kind that changes blocks. Tools have
// no tier set.
func BlockChangers() []BlockChanger {
	return []BlockChanger{Axe{}, Shovel{}, Hoe{}, Shears{}, Honeycomb{}}
}

// BlockChangerFor returns the kind of item that turns from, the block at pos in
// src, into wanted, compared through world.MatchesBuiltState. The item may have
// to be used more than once, such as an axe scraping copper stage by stage. It
// returns false when from already matches.
func BlockChangerFor(registry world.BlockRegistry, src world.BlockSource, pos cube.Pos, from, wanted world.Block) (BlockChanger, bool) {
	if world.MatchesBuiltState(registry, src, pos, wanted, from) {
		return nil, false
	}
	for _, changer := range BlockChangers() {
		for _, face := range cube.HorizontalFaces() {
			b := from
			for range blockChangeLimit {
				changed, ok := changer.ChangedBlock(src, pos, face, b)
				if !ok {
					break
				}
				if world.MatchesBuiltState(registry, src, pos, wanted, changed) {
					return changer, true
				}
				b = changed
			}
		}
	}
	return nil, false
}
