package launchermigrate

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

// theseusDBFileName — ім'я файлу бази.
const (
	theseusDBFileName       = "app.db"
	theseusLegacyDBFileName = "theseus_profiles.db"
)

// modrinthInstance — рядок з instances + instance_content_sets.
type modrinthInstance struct {
	Path          string
	Name          string
	IconPath      string
	GameVersion   string
	Loader        string
	LoaderVersion string
}

// scanModrinth сканує Modrinth App.
func scanModrinth() Launcher {
	l := Launcher{Kind: LauncherModrinth, Name: "Modrinth App", Packs: []Pack{}}
	settingsDir := modrinthSettingsDir()
	if settingsDir == "" || !dirExists(settingsDir) {
		l.DataDir = settingsDir
		return l
	}
	l.DataDir = settingsDir

	configDir := settingsDir
	dbPath := filepath.Join(settingsDir, theseusDBFileName)
	if !fileExists(dbPath) {
		dbPath = filepath.Join(settingsDir, theseusLegacyDBFileName)
	}
	rows, ok := readTheseusInstances(dbPath)
	if !ok {
		return l
	}

	if cd := readTheseusCustomDir(dbPath); cd != "" {
		configDir = cd
	}

	instancesDir := filepath.Join(configDir, "profiles")
	if !dirExists(instancesDir) {
		l.Found = true
		return l
	}
	l.Found = true

	for _, inst := range rows {
		instDir := filepath.Join(instancesDir, inst.Path)
		if !dirExists(instDir) {
			continue
		}
		p := Pack{
			Kind:          LauncherModrinth,
			ID:            inst.Path,
			Name:          firstNonEmpty(inst.Name, inst.Path),
			MCVersion:     inst.GameVersion,
			Loader:        normalizeModrinthLoader(inst.Loader),
			LoaderVersion: inst.LoaderVersion,
			GameDir:       instDir,
			IconPath:      "",
			SizeBytes:     dirSize(instDir),
		}
		if inst.IconPath != "" && fileExists(inst.IconPath) {
			p.IconPath = inst.IconPath
		} else {
			if cand := filepath.Join(instDir, "icon.png"); fileExists(cand) {
				p.IconPath = cand
			}
		}
		l.Packs = append(l.Packs, p)
	}
	return l
}

// modrinthSettingsDir повертає теку даних Modrinth App (або "").
func modrinthSettingsDir() string {
	if env := os.Getenv("THESEUS_CONFIG_DIR"); env != "" && dirExists(env) {
		return env
	}
	if appdata := os.Getenv("APPDATA"); appdata != "" {
		for _, name := range []string{"com.modrinth.theseus", "ModrinthApp"} {
			cand := filepath.Join(appdata, name)
			if dirExists(cand) {
				return cand
			}
		}
	}
	return ""
}

// readTheseusInstances читає інстанси з app.db (лише читання).
func readTheseusInstances(dbPath string) ([]modrinthInstance, bool) {
	if dbPath == "" || !fileExists(dbPath) {
		return nil, false
	}
	dsn := "file:" + filepath.ToSlash(dbPath) + "?mode=ro"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, false
	}
	defer db.Close()

	if rows, ok := queryTheseusCurrent(db); ok {
		return rows, true
	}
	return queryTheseusLegacy(db)
}

// queryTheseusCurrent читає поточну схему (instances + instance_content_sets).
func queryTheseusCurrent(db *sql.DB) ([]modrinthInstance, bool) {
	q := `SELECT i.path, i.name, COALESCE(i.icon_path, ''),
		COALESCE(cs.game_version, ''), COALESCE(cs.loader, ''), COALESCE(cs.loader_version, '')
	FROM instances i
	LEFT JOIN instance_content_sets cs ON cs.instance_id = i.id`
	rows, err := db.Query(q)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	var out []modrinthInstance
	for rows.Next() {
		var inst modrinthInstance
		if err := rows.Scan(&inst.Path, &inst.Name, &inst.IconPath,
			&inst.GameVersion, &inst.Loader, &inst.LoaderVersion); err != nil {
			return nil, false
		}
		out = append(out, inst)
	}
	if err := rows.Err(); err != nil {
		return nil, false
	}
	return out, true
}

// queryTheseusLegacy читає стару схему.
func queryTheseusLegacy(db *sql.DB) ([]modrinthInstance, bool) {
	q := `SELECT path, name, COALESCE(icon_path, ''), COALESCE(game_version, ''),
		COALESCE(mod_loader, ''), COALESCE(mod_loader_version, '')
	FROM profiles`
	rows, err := db.Query(q)
	if err != nil {
		return nil, false
	}
	defer rows.Close()
	var out []modrinthInstance
	for rows.Next() {
		var inst modrinthInstance
		if err := rows.Scan(&inst.Path, &inst.Name, &inst.IconPath,
			&inst.GameVersion, &inst.Loader, &inst.LoaderVersion); err != nil {
			return nil, false
		}
		out = append(out, inst)
	}
	if err := rows.Err(); err != nil {
		return nil, false
	}
	return out, true
}

// readTheseusCustomDir читає custom_dir з таблиці settings (перенесена тека інстансів Modrinth App).
func readTheseusCustomDir(dbPath string) string {
	if dbPath == "" || !fileExists(dbPath) {
		return ""
	}
	dsn := "file:" + filepath.ToSlash(dbPath) + "?mode=ro"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return ""
	}
	defer db.Close()
	var customDir sql.NullString
	err = db.QueryRow(`SELECT custom_dir FROM settings LIMIT 1`).Scan(&customDir)
	if err != nil {
		return ""
	}
	if !customDir.Valid || customDir.String == "" {
		return ""
	}
	dir := strings.TrimSpace(customDir.String)
	if dir == "" {
		return ""
	}
	return dir
}

// normalizeModrinthLoader приводить loader з app.db до канонічного вигляду.
func normalizeModrinthLoader(loader string) string {
	switch strings.ToLower(strings.TrimSpace(loader)) {
	case "forge", "fabric", "quilt", "neoforge", "vanilla":
		return strings.ToLower(strings.TrimSpace(loader))
	default:
		return "vanilla"
	}
}

var _ = fmt.Sprintf
