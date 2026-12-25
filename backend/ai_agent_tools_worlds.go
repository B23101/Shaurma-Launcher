package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"time"

	"shaurma-launcher-backend/internal/blockinfo"
	"shaurma-launcher-backend/internal/multibuild"
	"shaurma-launcher-backend/internal/worldedit"
)

// Інструменти світів, варіантів, пісочниці й груп модів.

// aiWorldOwner — чий світ: збірки (pack_id) або сервера (server_id).
func aiWorldOwner(g argMap) (kind, id string, err error) {
	switch {
	case g.str("pack_id") != "" && g.str("server_id") != "":
		return "", "", errors.New("передайте щось одне: pack_id або server_id")
	case g.str("pack_id") != "":
		return worldKindPack, g.str("pack_id"), nil
	case g.str("server_id") != "":
		return worldKindServer, g.str("server_id"), nil
	}
	return "", "", errors.New("потрібен pack_id або server_id")
}

var aiOwnerProps = map[string]string{"pack_id": "id збірки (або server_id)", "server_id": "id сервера (або pack_id)", "world": "тека світу з list_worlds"}

func aiProps(extra map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range aiOwnerProps {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

// aiMap — текстові пари з об'єкта аргументів.
func aiMap(g argMap, key string) map[string]string {
	m, _ := g[key].(map[string]any)
	out := map[string]string{}
	for k, v := range m {
		switch x := v.(type) {
		case string:
			out[k] = x
		case bool:
			out[k] = map[bool]string{true: "true", false: "false"}[x]
		case float64:
			out[k] = strconv.FormatFloat(x, 'f', -1, 64)
		}
	}
	return out
}

const (
	aiMapSide   = 1024 // пікселів на бік: більша картинка лише витрачає розмову
	aiMaxBlocks = 60
)

func init() {
	world := func(name, desc string, extra map[string]string, required []string, write bool, run func(a *App, g argMap, kind, id, w string) (any, error)) {
		regTool(aiTool{name: name, desc: desc, props: aiProps(extra), required: append([]string{"world"}, required...), write: write,
			run: func(a *App, g argMap) (any, error) {
				kind, id, err := aiWorldOwner(g)
				if err != nil {
					return nil, err
				}
				if err := g.require(append([]string{"world"}, required...)...); err != nil {
					return nil, err
				}
				return run(a, g, kind, id, g.str("world"))
			}})
	}

	regTool(aiTool{
		name: "list_worlds", desc: "Світи збірки або сервера: назва, версія, режим, seed, розмір, резервні копії, автокопії.",
		props: map[string]string{"pack_id": aiOwnerProps["pack_id"], "server_id": aiOwnerProps["server_id"]},
		run: func(a *App, g argMap) (any, error) {
			kind, id, err := aiWorldOwner(g)
			if err != nil {
				return nil, err
			}
			v, err := a.GetWorldBackups(kind, id)
			for i := range v.Worlds {
				v.Worlds[i].Icon, v.Worlds[i].CloudAccount = "", ""
			}
			return v, err
		},
	})
	world("get_world_settings", "Параметри світу з level.dat: режим, складність, правила гри, точка появи, погода. key звідси йде в set_world_settings.", nil, nil, false,
		func(a *App, _ argMap, kind, id, w string) (any, error) { return a.GetWorldSettings(kind, id, w) })
	world("list_world_players", "Гравці, які були у світі: нік, файл даних, вимір і координати.", nil, nil, false,
		func(a *App, _ argMap, kind, id, w string) (any, error) { return a.WorldPlayers(kind, id, w) })
	world("get_world_player", "Дані гравця: режим, здоров'я, досвід, місце, точка відродження.", map[string]string{"player_file": "file з list_world_players"}, []string{"player_file"}, false,
		func(a *App, g argMap, kind, id, w string) (any, error) {
			return a.GetWorldPlayer(kind, id, w, g.str("player_file"))
		})
	world("get_world_inventory", "Речі гравця: інвентар, броня, скриня Краю (слоти e0…), зачарування; missing=true — мода предмета вже немає.", map[string]string{"player_file": "file з list_world_players"}, []string{"player_file"}, false,
		func(a *App, g argMap, kind, id, w string) (any, error) {
			inv, err := a.GetWorldInventory(kind, id, w, g.str("player_file"), "uk")
			inv.Icons = nil
			return inv, err
		})
	world("scan_world_blocks", "Які блоки є у світі й скільки. only_missing=true — лише блоки, модів яких уже немає (зникнуть, щойно світ відкриють). На великому світі триває хвилини.",
		map[string]string{"only_missing": "(bool) лише зниклі блоки"}, nil, false,
		func(a *App, g argMap, kind, id, w string) (any, error) {
			v, err := a.ScanWorldBlocks(kind, id, w, "uk")
			if err != nil {
				return nil, err
			}
			if g.boolean("only_missing", false) {
				v.Blocks = slices.DeleteFunc(v.Blocks, func(b WorldBlock) bool { return b.State != blockinfo.Missing })
			}
			all := len(v.Blocks)
			v.Blocks = v.Blocks[:min(all, aiMaxBlocks)]
			return map[string]any{"blocks": v.Blocks, "kinds": all, "total": v.Total, "chunks": v.Chunks, "broken_chunks": v.Broken, "can_replace": v.CanReplace}, nil
		})
	world("find_world_block", "Де у світі стоїть блок: чанки, найбагатші першими (координата блока = чанк × 16).",
		map[string]string{"block": "id блока, напр. minecraft:spawner", "dimension": "вимір, за замовч. minecraft:overworld"}, []string{"block"}, false,
		func(a *App, g argMap, kind, id, w string) (any, error) {
			dim := g.str("dimension")
			if dim == "" {
				dim = "minecraft:overworld"
			}
			v, err := a.FindWorldBlock(kind, id, w, dim, g.str("block"))
			v.Chunks = v.Chunks[:min(len(v.Chunks), 50)]
			return v, err
		})
	world("view_world_map", "Картинка ділянки світу згори. Ділянка до 1024 блоків на бік; що менша, то детальніша.",
		map[string]string{"x": "(int) центр X у блоках", "z": "(int) центр Z у блоках", "size": "(int) бік ділянки в блоках, 16…1024, за замовч. 256",
			"dimension": "вимір, за замовч. minecraft:overworld", "max_y": "(int) зріз: не показувати вище цієї висоти"}, nil, false, aiWorldMap)
	world("list_world_edits", "Правки світу, які можна скасувати.", nil, nil, false,
		func(a *App, _ argMap, kind, id, w string) (any, error) { return a.WorldUndoList(kind, id, w) })
	world("list_world_copies", "Резервні копії світу.", nil, nil, false,
		func(a *App, _ argMap, kind, id, w string) (any, error) { return a.ListWorldCopies(kind, id, w) })

	world("make_world_copy", "Зробити резервну копію світу зараз.", nil, nil, true,
		func(a *App, _ argMap, kind, id, w string) (any, error) {
			queued, err := a.BackupWorldNow(kind, id, w)
			return map[string]bool{"queued_until_game_exit": queued}, err
		})
	world("restore_world_copy", "Відновити копію світу як НОВИЙ світ поруч; чинний світ не змінюється.",
		map[string]string{"copy_id": "id з list_world_copies", "new_name": "назва теки нового світу (латиниця)"}, []string{"copy_id", "new_name"}, true,
		func(a *App, g argMap, kind, id, w string) (any, error) {
			return a.RestoreWorldCopy(kind, id, w, g.str("copy_id"), g.str("new_name"))
		})
	world("set_world_autobackup", "Автоматичні копії світу.",
		map[string]string{"enabled": "(bool) увімкнути", "on_exit": "(bool) після виходу з гри чи зупинки сервера", "on_start": "(bool) перед запуском",
			"interval_min": "(int) лише сервер: кожні N хвилин, 0 — ні", "keep_count": "(int) скільки копій тримати"}, nil, true,
		func(a *App, g argMap, kind, id, w string) (any, error) {
			v, err := a.GetWorldBackups(kind, id)
			if err != nil {
				return nil, err
			}
			i := slices.IndexFunc(v.Worlds, func(x WorldBackupWorld) bool { return x.Name == w })
			if i < 0 {
				return nil, errors.New("світ не знайдено")
			}
			c := v.Worlds[i].Config
			c.Enabled = g.boolean("enabled", true)
			c.OnExit, c.OnStart = g.boolean("on_exit", c.OnExit), g.boolean("on_start", c.OnStart)
			c.IntervalMin, c.KeepCount = max(g.integer("interval_min", c.IntervalMin), 0), min(max(g.integer("keep_count", c.KeepCount), 1), 200)
			return "ok", a.SetWorldBackupConfig(kind, id, w, c)
		})

	world("set_world_settings", "Змінити параметри світу. Перед зміною лаунчер робить копію; скасування — undo_world_edit. Світ має бути закритий.",
		map[string]string{"changes": "об'єкт {key: value} з ключами з get_world_settings"}, nil, true,
		func(a *App, g argMap, kind, id, w string) (any, error) {
			ch := aiMap(g, "changes")
			if len(ch) == 0 {
				return nil, errors.New("changes порожній")
			}
			return a.SaveWorldSettings(kind, id, w, ch, true)
		})
	world("set_world_player", "Змінити дані гравця: режим, здоров'я, досвід, місце, точку відродження. Копія робиться сама.",
		map[string]string{"player_file": "file з list_world_players", "changes": "об'єкт {key: value} з ключами з get_world_player"}, []string{"player_file"}, true,
		func(a *App, g argMap, kind, id, w string) (any, error) {
			ch := aiMap(g, "changes")
			if len(ch) == 0 {
				return nil, errors.New("changes порожній")
			}
			players, err := a.WorldPlayers(kind, id, w)
			if err != nil {
				return nil, err
			}
			i := slices.IndexFunc(players, func(p WorldMapPlayer) bool { return p.File == g.str("player_file") })
			if i < 0 {
				return nil, errors.New("гравця не знайдено")
			}
			return a.SaveWorldPlayer(kind, id, w, players[i].File, players[i].Name, ch, true)
		})
	world("replace_world_blocks", "Замінити блоки в усьому світі (напр. зниклі блоки моду на minecraft:air). Копія робиться сама; скасування — undo_world_edit.",
		map[string]string{"from": "id блоків через кому", "to": "id нового блока", "dimensions": "виміри через кому; порожньо — усі"}, []string{"from", "to"}, true,
		func(a *App, g argMap, kind, id, w string) (any, error) {
			return a.ReplaceWorldBlocks(WorldReplaceRequest{Kind: kind, ID: id, World: w, From: aiCSV(g.str("from")), To: g.str("to"), Dims: aiCSV(g.str("dimensions")), Backup: true})
		})
	world("undo_world_edit", "Скасувати правку світу зі списку list_world_edits. Якщо у світ після неї грали, лаунчер відмовить: рішення за користувачем.",
		map[string]string{"undo_id": "id з list_world_edits"}, []string{"undo_id"}, true,
		func(a *App, g argMap, kind, id, w string) (any, error) {
			return "ok", a.WorldUndo(kind, id, w, g.str("undo_id"), false)
		})

	pack := func(name, desc string, props map[string]string, required []string, write bool, run func(a *App, g argMap, id string) (any, error)) {
		p := map[string]string{"pack_id": "id збірки"}
		for k, v := range props {
			p[k] = v
		}
		regTool(aiTool{name: name, desc: desc, props: p, required: append([]string{"pack_id"}, required...), write: write,
			run: func(a *App, g argMap) (any, error) {
				if err := g.require(append([]string{"pack_id"}, required...)...); err != nil {
					return nil, err
				}
				return run(a, g, g.str("pack_id"))
			}})
	}
	pack("list_variants", "Варіанти збірки: дерево, що від чого успадковано, незгоди й спільні файли.", nil, nil, false,
		func(a *App, _ argMap, id string) (any, error) { return a.GetMultiBuild(id), nil })
	pack("get_variant_rules", "Що варіант бере від основи: режими sync | once | off для mods, shaderpacks, resourcepacks, config, other.", nil, nil, false,
		func(a *App, _ argMap, id string) (any, error) { return a.GetVariantRules(id), nil })
	pack("create_variant", "Створити варіант збірки: окремий набір модів і світів усередині тієї самої збірки. Основа не змінюється, тож це безпечний спосіб щось перевірити.",
		map[string]string{"label": "назва варіанта", "empty": "(bool) порожній, без успадкування"}, []string{"label"}, true,
		func(a *App, g argMap, id string) (any, error) {
			variant, err := a.CreateVariant(CreateVariantRequest{Parent: id, Label: g.str("label"), Empty: g.boolean("empty", false)})
			return map[string]string{"id": variant, "note": "файли копіюються у фоні: стан видно в list_builds"}, err
		})
	pack("sync_variant", "Оновити варіант з основи зараз.", nil, nil, true,
		func(a *App, _ argMap, id string) (any, error) {
			changed, err := a.SyncVariant(id)
			return map[string]bool{"changed": changed}, err
		})
	pack("set_inherited_mod", "Успадкований мод варіанта: off — не брати від основи, mine — зробити своїм, щоб міняти окремо.",
		map[string]string{"file_name": "файл мода", "action": "off | mine"}, []string{"file_name", "action"}, true,
		func(a *App, g argMap, id string) (any, error) {
			return "ok", a.SetInheritedMod(id, g.str("file_name"), g.str("action"))
		})
	pack("set_variant_rule", "Змінити, як варіант бере категорію від основи. dry_run=true (за замовч.) лише показує, скільки файлів зміниться.",
		map[string]string{"category": "mods | shaderpacks | resourcepacks | config | other", "mode": "sync | once | off", "dry_run": "(bool) true — лише звіт"}, []string{"category", "mode"}, true,
		func(a *App, g argMap, id string) (any, error) {
			cat, mode := g.str("category"), g.str("mode")
			if !slices.Contains(multibuild.Categories, cat) || !slices.Contains([]string{multibuild.ModeSync, multibuild.ModeOnce, multibuild.ModeOff}, mode) {
				return nil, errors.New("невідома category або mode")
			}
			rules := a.GetVariantRules(id)
			r := rules.Categories[cat]
			r.Mode = mode
			rules.Categories[cat] = r
			if g.boolean("dry_run", true) {
				return a.PreviewRulesChange(id, rules)
			}
			return "ok", a.UpdateVariantRules(id, rules)
		})
	pack("get_build_sandbox", "Чи запускається збірка в пісочниці (без доступу до особистих файлів) і чому.", nil, nil, false,
		func(a *App, _ argMap, id string) (any, error) { return a.GetPackSandbox(id), nil })
	pack("enable_build_sandbox", "Увімкнути пісочницю для збірки. Вимкнути захист може лише користувач.", nil, nil, true,
		func(a *App, _ argMap, id string) (any, error) { return "ok", a.SetPackSandbox(id, "always") })
	pack("list_mod_groups", "Групи модів збірки (для порядку в списку).", nil, nil, false,
		func(a *App, _ argMap, id string) (any, error) { return a.GetModGroups(id), nil })
	regTool(aiTool{
		name: "diagnose_server", desc: "Чому сервер не запустився або впав: знайдені лаунчером причини, докази з журналу і що зробити.",
		props: map[string]string{"server_id": "id сервера"}, required: []string{"server_id"},
		run: func(a *App, g argMap) (any, error) {
			if err := g.require("server_id"); err != nil {
				return nil, err
			}
			res, err := a.srvAPI.AnalyzeServerCrash(g.str("server_id"))
			return map[string]any{"found": res.Found, "healthy": res.Healthy, "error": res.Error, "file": res.FileName, "findings": res.Findings(), "text": res.Analysis}, err
		},
	})
}

func aiWorldMap(a *App, g argMap, kind, id, world string) (any, error) {
	size := min(max(g.integer("size", 256), 16), aiMapSide)
	scale := 1
	for _, s := range worldedit.PhotoScales {
		if s*size <= aiMapSide {
			scale = s
		}
	}
	_, w, err := a.worldFor(kind, id, world)
	if err != nil {
		return nil, err
	}
	dim := g.str("dimension")
	if dim == "" {
		dim = "minecraft:overworld"
	}
	d, err := w.Dim(dim)
	if err != nil {
		return nil, err
	}
	x, z := g.integer("x", 0)-size/2, g.integer("z", 0)-size/2
	cat, _ := a.blockCatalog(kind, id)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var out bytes.Buffer
	style := worldedit.PhotoStyle{Scale: scale, Flat: scale < 8, MaxY: g.integer("max_y", worldedit.NoCut)}
	if err := w.Photo(ctx, d, worldedit.Area{X0: x, Z0: z, X1: x + size, Z1: z + size}, style, cat, &out, nil); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("цю ділянку ще не згенеровано")
		}
		return nil, err
	}
	return aiImage{Data: out.Bytes(), Mime: "image/png", Text: "карта світу: X " + itoa(x) + "…" + itoa(x+size) + ", Z " + itoa(z) + "…" + itoa(z+size) + ", " + itoa(scale) + " пікс. на блок, північ угорі"}, nil
}
