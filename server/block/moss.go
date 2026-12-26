package block

type Moss struct {
	solid
	Pale bool
}

func (m Moss) BreakInfo() BreakInfo {
	return newBreakInfo(0.1, alwaysHarvestable, hoeEffective, oneOf(m))
}

func (m Moss) FlammabilityInfo() FlammabilityInfo {
	if m.Pale {
		return newFlammabilityInfo(15, 100, true)
	}
	return FlammabilityInfo{}
}

func (Moss) CompostChance() float64 { return 0.65 }

func (m Moss) EncodeItem() (string, int16) {
	name, _ := m.EncodeBlock()
	return name, 0
}

func (m Moss) EncodeBlock() (string, map[string]any) {
	if m.Pale {
		return "minecraft:pale_moss_block", nil
	}
	return "minecraft:moss_block", nil
}
