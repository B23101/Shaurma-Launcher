package worldedit

import "testing"

// Номери ID сталі: зсув у таблиці перейменував би блоки старих світів.
func TestLegacyTable(t *testing.T) {
	tab := &legacyTable{}
	for id, want := range map[uint16]string{1: "stone", 2: "grass_block", 7: "bedrock", 9: "water", 17: "oak_log", 35: "white_wool", 54: "chest",
		79: "ice", 89: "glowstone", 98: "stone_bricks", 110: "mycelium", 121: "end_stone", 133: "emerald_block", 138: "beacon", 155: "quartz_block",
		159: "white_terracotta", 165: "slime_block", 169: "sea_lantern", 172: "terracotta", 174: "packed_ice", 179: "red_sandstone", 197: "dark_oak_door",
		206: "end_stone_bricks", 208: "dirt_path", 213: "magma_block", 218: "observer", 234: "black_shulker_box", 235: "white_glazed_terracotta",
		251: "white_concrete", 255: "structure_block"} {
		if got := tab.name(id, 0); got != "minecraft:"+want {
			t.Errorf("%d: %s, а має бути %s", id, got, want)
		}
	}
	if len(legacyNames) != 256 {
		t.Errorf("записів %d", len(legacyNames))
	}
}
