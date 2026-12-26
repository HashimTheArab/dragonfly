package recipe

import "testing"

type strictBanner int16

func (b strictBanner) EncodeItem() (string, int16) { return "minecraft:banner", int16(b) }

func (b strictBanner) EncodeNBT() map[string]any { return map[string]any{"Base": int32(b)} }

func (strictBanner) DecodeNBT(data map[string]any) any { return strictBanner(data["Base"].(int32)) }

func TestCatalogItem_SkipsCustomNBTDecoder(t *testing.T) {
	decodeCatalogItem(strictBanner(1), map[string]any{"Type": int32(0)})
}
