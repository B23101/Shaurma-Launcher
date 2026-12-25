package worldedit

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"shaurma-launcher-backend/internal/nbt"
)

// legacyNames — ID блоків до 1.13 у сучасних назвах; де від metadata залежить вигляд, через «|» перелічені варіанти.
var legacyNames = strings.Fields(`air stone|granite|polished_granite|diorite|polished_diorite|andesite|polished_andesite grass_block
dirt|coarse_dirt|podzol cobblestone oak_planks|spruce_planks|birch_planks|jungle_planks|acacia_planks|dark_oak_planks oak_sapling bedrock
water water lava lava sand|red_sand gravel gold_ore iron_ore coal_ore oak_log|spruce_log|birch_log|jungle_log
oak_leaves|spruce_leaves|birch_leaves|jungle_leaves sponge glass lapis_ore lapis_block dispenser sandstone note_block red_bed powered_rail detector_rail
sticky_piston cobweb short_grass dead_bush piston piston_head white_wool|orange_wool|magenta_wool|light_blue_wool|yellow_wool|lime_wool|pink_wool|gray_wool|light_gray_wool|cyan_wool|purple_wool|blue_wool|brown_wool|green_wool|red_wool|black_wool
moving_piston dandelion poppy brown_mushroom red_mushroom gold_block iron_block smooth_stone smooth_stone_slab bricks tnt bookshelf mossy_cobblestone
obsidian torch fire spawner oak_stairs chest redstone_wire diamond_ore diamond_block crafting_table wheat farmland furnace furnace oak_sign oak_door
ladder rail cobblestone_stairs oak_wall_sign lever stone_pressure_plate iron_door oak_pressure_plate redstone_ore redstone_ore redstone_torch
redstone_torch stone_button snow ice snow_block cactus clay sugar_cane jukebox oak_fence pumpkin netherrack soul_sand glowstone nether_portal
jack_o_lantern cake repeater repeater white_stained_glass oak_trapdoor infested_stone stone_bricks brown_mushroom_block red_mushroom_block iron_bars
glass_pane melon pumpkin_stem melon_stem vine oak_fence_gate brick_stairs stone_brick_stairs mycelium lily_pad nether_bricks nether_brick_fence
nether_brick_stairs nether_wart enchanting_table brewing_stand cauldron end_portal end_portal_frame end_stone dragon_egg redstone_lamp redstone_lamp
oak_slab oak_slab cocoa sandstone_stairs emerald_ore ender_chest tripwire_hook tripwire emerald_block spruce_stairs birch_stairs jungle_stairs
command_block beacon cobblestone_wall flower_pot carrots potatoes oak_button skeleton_skull anvil trapped_chest light_weighted_pressure_plate
heavy_weighted_pressure_plate comparator comparator daylight_detector redstone_block nether_quartz_ore hopper quartz_block quartz_stairs activator_rail
dropper white_terracotta|orange_terracotta|magenta_terracotta|light_blue_terracotta|yellow_terracotta|lime_terracotta|pink_terracotta|gray_terracotta|light_gray_terracotta|cyan_terracotta|purple_terracotta|blue_terracotta|brown_terracotta|green_terracotta|red_terracotta|black_terracotta
white_stained_glass_pane acacia_leaves|dark_oak_leaves acacia_log|dark_oak_log acacia_stairs dark_oak_stairs slime_block barrier iron_trapdoor
prismarine|prismarine_bricks|dark_prismarine sea_lantern hay_block white_carpet terracotta coal_block packed_ice sunflower white_banner white_wall_banner
daylight_detector red_sandstone red_sandstone_stairs red_sandstone_slab red_sandstone_slab spruce_fence_gate birch_fence_gate jungle_fence_gate
dark_oak_fence_gate acacia_fence_gate spruce_fence birch_fence jungle_fence dark_oak_fence acacia_fence spruce_door birch_door jungle_door acacia_door
dark_oak_door end_rod chorus_plant chorus_flower purpur_block purpur_pillar purpur_stairs purpur_slab purpur_slab end_stone_bricks beetroots dirt_path
end_gateway repeating_command_block chain_command_block frosted_ice magma_block nether_wart_block red_nether_bricks bone_block structure_void observer
white_shulker_box orange_shulker_box magenta_shulker_box light_blue_shulker_box yellow_shulker_box lime_shulker_box pink_shulker_box gray_shulker_box
light_gray_shulker_box cyan_shulker_box purple_shulker_box blue_shulker_box brown_shulker_box green_shulker_box red_shulker_box black_shulker_box
white_glazed_terracotta orange_glazed_terracotta magenta_glazed_terracotta light_blue_glazed_terracotta yellow_glazed_terracotta lime_glazed_terracotta
pink_glazed_terracotta gray_glazed_terracotta light_gray_glazed_terracotta cyan_glazed_terracotta purple_glazed_terracotta blue_glazed_terracotta
brown_glazed_terracotta green_glazed_terracotta red_glazed_terracotta black_glazed_terracotta
white_concrete|orange_concrete|magenta_concrete|light_blue_concrete|yellow_concrete|lime_concrete|pink_concrete|gray_concrete|light_gray_concrete|cyan_concrete|purple_concrete|blue_concrete|brown_concrete|green_concrete|red_concrete|black_concrete
white_concrete_powder structure_void structure_void structure_block`)

// legacyTable — назви блоків за ID для одного світу: ванільні плюс реєстр Forge з level.dat.
type legacyTable struct{ modded map[uint16]string }

func (w World) legacyTable() *legacyTable {
	t := &legacyTable{modded: map[uint16]string{}}
	b, err := os.ReadFile(filepath.Join(w.Dir, "level.dat"))
	if err != nil {
		return t
	}
	root, _, err := nbt.ReadFile(b)
	if err != nil {
		return t
	}
	fml := root.Compound.Compound("FML")
	add := func(l *nbt.List, strip string) {
		for _, e := range l.Compounds() {
			name := e.Str("K")
			if strip != "" {
				if !strings.HasPrefix(name, strip) {
					continue
				}
				name = name[len(strip):]
			}
			if id, ok := e.Int("V"); ok && id >= 0 && id < 4096 && !strings.HasPrefix(name, "minecraft:") {
				t.modded[uint16(id)] = strings.ToLower(name)
			}
		}
	}
	// 1.9–1.12 — реєстр блоків; 1.7.10 — спільний список, де блоки позначені \x01.
	add(fml.Compound("Registries").Compound("minecraft:blocks").List("ids"), "")
	add(fml.List("ItemData"), "\x01")
	return t
}

func (t *legacyTable) name(id uint16, meta uint8) string {
	if n := t.modded[id]; n != "" {
		return n
	}
	if int(id) < len(legacyNames) {
		v := strings.Split(legacyNames[id], "|")
		if len(v) == 1 {
			return "minecraft:" + v[0]
		}
		m := int(meta)
		if len(v) <= 4 {
			m &= 3
		}
		return "minecraft:" + v[min(m, len(v)-1)]
	}
	return "id:" + strconv.Itoa(int(id))
}

// legacyBiomes — ID біомів до 1.18, від яких залежить відтінок трави, листя й води.
var legacyBiomes = map[int32]string{0: "ocean", 1: "plains", 2: "desert", 3: "windswept_hills", 4: "forest", 5: "taiga", 6: "swamp", 7: "river",
	8: "nether_wastes", 9: "the_end", 10: "frozen_ocean", 11: "frozen_river", 12: "snowy_plains", 13: "snowy_plains", 14: "mushroom_fields",
	15: "mushroom_fields", 16: "beach", 17: "desert", 18: "forest", 19: "taiga", 20: "windswept_hills", 21: "jungle", 22: "jungle",
	23: "sparse_jungle", 24: "deep_ocean", 25: "stony_shore", 26: "snowy_beach", 27: "birch_forest", 28: "birch_forest", 29: "dark_forest",
	30: "snowy_taiga", 31: "snowy_taiga", 32: "old_growth_pine_taiga", 33: "old_growth_pine_taiga", 34: "windswept_forest", 35: "savanna",
	36: "savanna_plateau", 37: "badlands", 38: "wooded_badlands", 39: "badlands", 44: "warm_ocean", 45: "lukewarm_ocean", 46: "cold_ocean",
	47: "warm_ocean", 48: "deep_lukewarm_ocean", 49: "deep_cold_ocean", 50: "deep_frozen_ocean", 129: "sunflower_plains", 130: "desert",
	131: "windswept_gravelly_hills", 132: "flower_forest", 133: "taiga", 134: "swamp", 140: "ice_spikes", 149: "jungle", 151: "sparse_jungle",
	155: "old_growth_birch_forest", 156: "old_growth_birch_forest", 157: "dark_forest", 158: "snowy_taiga", 160: "old_growth_spruce_taiga",
	161: "old_growth_spruce_taiga", 162: "windswept_gravelly_hills", 163: "windswept_savanna", 164: "windswept_savanna", 165: "eroded_badlands",
	166: "wooded_badlands", 167: "badlands", 168: "bamboo_jungle", 169: "bamboo_jungle", 170: "soul_sand_valley", 171: "crimson_forest",
	172: "warped_forest", 173: "basalt_deltas", 174: "dripstone_caves", 175: "lush_caves", 177: "meadow", 178: "grove", 179: "snowy_slopes",
	180: "jagged_peaks", 181: "frozen_peaks", 182: "stony_peaks"}
