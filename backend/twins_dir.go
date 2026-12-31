package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"shaurma-launcher-backend/internal/mcoptions"
	"shaurma-launcher-backend/internal/pathlink"
)

// twinLinkedDirs — теки збірки, які гра лише читає: твінок бере їх за посиланням, без копій.
var twinLinkedDirs = []string{"mods", "kubejs", "scripts", "defaultconfigs"}

// twinMaxConfigFile — більші файли в config — це зазвичай кеш модів, твінку він не потрібен.
const twinMaxConfigFile = 32 << 20

// prepareTwinDir збирає профіль твінка: моди збірки за посиланням, власна копія config і легкі налаштування гри.
func prepareTwinDir(packDir, dir string, visible bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range twinLinkedDirs {
		if err := linkTwinDir(filepath.Join(packDir, name), filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	if err := copyTwinConfig(filepath.Join(packDir, "config"), filepath.Join(dir, "config")); err != nil {
		return err
	}
	return writeTwinOptions(packDir, dir, visible)
}

func linkTwinDir(src, link string) error {
	_, srcErr := os.Stat(src)
	if pathlink.IsLink(link) {
		if srcErr == nil && filepath.Clean(pathlink.Resolve(link)) == filepath.Clean(pathlink.Resolve(src)) {
			return nil
		}
		if err := os.Remove(link); err != nil {
			return err
		}
	}
	if srcErr != nil {
		return nil
	}
	// Порожню теку гра могла створити сама; теку з файлами не чіпаємо.
	if err := os.Remove(link); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return pathlink.MakeDirLink(link, pathlink.Resolve(src))
}

// copyTwinConfig копіює config збірки, пропускаючи незмінені файли.
func copyTwinConfig(src, dst string) error {
	src = pathlink.Resolve(src)
	if _, err := os.Stat(src); err != nil {
		return nil
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > twinMaxConfigFile {
			return nil
		}
		if have, err := os.Stat(to); err == nil && have.Size() == info.Size() && have.ModTime().Equal(info.ModTime()) {
			return nil
		}
		return copyTwinFile(p, to, info)
	})
}

func copyTwinFile(src, dst string, info fs.FileInfo) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}

// writeTwinOptions пише options.txt твінка: налаштування збірки з найменшою графікою, без звуку й вікон-підказок.
func writeTwinOptions(packDir, dir string, visible bool) error {
	opts, err := mcoptions.ParseFile(filepath.Join(packDir, "options.txt"))
	if err != nil || opts == nil {
		opts = map[string]string{}
	}
	fps := "10"
	if visible {
		fps = "30"
	}
	for k, v := range map[string]string{
		"maxFps": fps, "enableVsync": "false", "fullscreen": "false",
		"renderDistance": "2", "simulationDistance": "5", "graphicsMode": "0", "particles": "2", "mipmapLevels": "0",
		"soundCategory_master": "0.0", "narrator": "0",
		"resourcePacks": "[]", "incompatibleResourcePacks": "[]",
		"pauseOnLostFocus": "false", "tutorialStep": "none", "joinedFirstServer": "true",
		"skipMultiplayerWarning": "true", "onboardAccessibility": "false",
	} {
		opts[k] = v
	}
	return mcoptions.WriteFile(filepath.Join(dir, "options.txt"), opts)
}
