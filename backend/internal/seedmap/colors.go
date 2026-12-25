package seedmap

// Кольори біомів на карті за seed: море синє, ліси зелені, пустелі жовті — щоб читалось без легенди.
var biomeColors = map[string]uint32{
	"ocean": 0x1F3F8F, "deep_ocean": 0x17306F, "warm_ocean": 0x2FA9C4, "lukewarm_ocean": 0x2A7FB5, "deep_lukewarm_ocean": 0x21669A,
	"cold_ocean": 0x2B4C9B, "deep_cold_ocean": 0x213B7D, "frozen_ocean": 0x8FA6DB, "deep_frozen_ocean": 0x7389C4, "river": 0x3D6FD1, "frozen_river": 0xA5BDF0,
	"beach": 0xEBDC9A, "snowy_beach": 0xF2EBC9, "stony_shore": 0x9A9A94, "plains": 0x8DB360, "sunflower_plains": 0xB3C94F, "snowy_plains": 0xF3F6F8,
	"ice_spikes": 0xBFE1F2, "desert": 0xF2CE6B, "forest": 0x3F8A3A, "flower_forest": 0x6FA84A, "birch_forest": 0x6BA66B, "old_growth_birch_forest": 0x589458,
	"dark_forest": 0x2C5A24, "pale_garden": 0x9CA39A, "dappled_forest": 0x9BB04A, "taiga": 0x2E7A63, "snowy_taiga": 0x7FA79C, "old_growth_pine_taiga": 0x5E7A4C,
	"old_growth_spruce_taiga": 0x4B6B45, "savanna": 0xBDB25F, "savanna_plateau": 0xA79D64, "windswept_savanna": 0xD0C98A, "windswept_hills": 0x7F8F7F,
	"windswept_forest": 0x5A7D5A, "windswept_gravelly_hills": 0x969C96, "jungle": 0x4E9A12, "sparse_jungle": 0x79AD3B, "bamboo_jungle": 0x84B21E,
	"badlands": 0xD5652A, "eroded_badlands": 0xF08B4C, "wooded_badlands": 0xB0844F, "swamp": 0x4C6B4A, "mangrove_swamp": 0x5F7F45,
	"mushroom_fields": 0xC05FC0, "meadow": 0x7DC98A, "cherry_grove": 0xF5A6C8, "grove": 0xA9C9B5, "snowy_slopes": 0xD9E7EE, "frozen_peaks": 0xC3D6EA,
	"jagged_peaks": 0xE4E8EE, "stony_peaks": 0xB7B2A5, "nether_wastes": 0x7A2F2F, "soul_sand_valley": 0x4E4238, "crimson_forest": 0xA8202B,
	"warped_forest": 0x1C8C82, "basalt_deltas": 0x5B5A63, "the_end": 0xDDE0A5, "end_highlands": 0xC9CC8E, "end_midlands": 0xB2B57C, "end_barrens": 0x8E9166,
	"small_end_islands": 0x2A2638,
}

// Color — колір біома (сірий, якщо біом новий).
func Color(biome string) uint32 {
	if c, ok := biomeColors[biome]; ok {
		return c
	}
	return 0x808080
}
