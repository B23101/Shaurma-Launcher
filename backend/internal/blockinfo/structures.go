package blockinfo

import "encoding/base64"

// structureTextures — значок структури з файлів самої гри: спершу офіційний із карт дослідника, далі впізнаваний предмет.
var structureTextures = map[string][]string{
	"villages":          {"map/decorations/plains_village", "item/bell"},
	"strongholds":       {"item/ender_eye"},
	"ancient_cities":    {"map/decorations/ancient_city", "item/echo_shard"},
	"woodland_mansions": {"map/decorations/woodland_mansion", "item/totem_of_undying"},
	"trial_chambers":    {"map/decorations/trial_chambers", "item/trial_key"},
	"ocean_monuments":   {"map/decorations/ocean_monument", "item/prismarine_crystals"},
	"pillager_outposts": {"item/crossbow_standby", "item/iron_axe"},
	"desert_pyramids":   {"map/decorations/desert_pyramid", "block/chiseled_sandstone"},
	"jungle_temples":    {"map/decorations/jungle_temple", "block/mossy_cobblestone"},
	"igloos":            {"block/snow", "item/snowball"},
	"swamp_huts":        {"map/decorations/swamp_hut", "item/cauldron"},
	"trail_ruins":       {"item/brush"},
	"abandoned_camp":    {"map/decorations/abandoned_camp", "item/campfire"},
	"nether_complexes":  {"item/blaze_rod"},
	"end_cities":        {"item/shulker_shell"},
	"ruined_portals":    {"block/crying_obsidian", "block/obsidian"},
	"shipwrecks":        {"item/oak_boat"},
	"ocean_ruins":       {"map/decorations/warm_ocean_ruins", "item/trident"},
	"buried_treasures":  {"map/decorations/red_x", "item/heart_of_the_sea"},
	"mineshafts":        {"map/decorations/mineshaft", "item/minecart"},
	"nether_fossils":    {"item/bone"},
}

// StructureIcons — data URL значків, набір -> картинка. jars — клієнтські jar, бажаніші першими.
func StructureIcons(jars []string) map[string]string {
	out := map[string]string{}
	open := map[string]*openJar{}
	defer func() {
		for _, j := range open {
			if j != nil {
				_ = j.close()
			}
		}
	}()
	for set, paths := range structureTextures {
	search:
		for _, p := range paths {
			for _, path := range jars {
				j, seen := open[path]
				if !seen {
					j = openPath(path)
					open[path] = j
				}
				if j == nil {
					continue
				}
				if data := readZip(j.files["assets/minecraft/textures/"+p+".png"], 1<<20); data != nil {
					out[set] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
					break search
				}
			}
		}
	}
	return out
}
