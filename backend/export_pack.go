package main

import (
	"os"
	"path/filepath"
	"shaurma-launcher-backend/internal/crashguard"
	"strings"

	"shaurma-launcher-backend/internal/api"
	"shaurma-launcher-backend/internal/custompack"
	"shaurma-launcher-backend/internal/export"
)

// ExportCandidate — елемент дерева вибору (транзитний тип для фронтенду).
type ExportCandidate = export.ExportCandidate

// ExportPackRequest — параметри експорту з фронтенду.
type ExportPackRequest struct {
	PackID   string   `json:"packId"`
	Name     string   `json:"name"`
	Version  string   `json:"version"`
	Summary  string   `json:"summary,omitempty"`
	Author   string   `json:"author,omitempty"`
	Formats  []string `json:"formats"`
	OutDir   string   `json:"outDir"`
	Included []string `json:"included"`
	Excluded []string `json:"excluded"`
	Force    bool     `json:"force"`
}

// ExportPackResult — результат експорту.
type ExportPackResult struct {
	Files     []string `json:"files"`
	Conflicts []string `json:"conflicts,omitempty"`
}

// ListExportCandidates повертає кореневі папки й файли для діалогу експорту.
func (a *App) ListExportCandidates(packID string) ([]export.ExportCandidate, error) {
	return a.ListExportFolderCandidates(packID, "")
}

// ListExportFolderCandidates повертає безпосередній вміст папки збірки.
func (a *App) ListExportFolderCandidates(packID, folder string) ([]export.ExportCandidate, error) {
	build, err := a.resolveLaunchBuild(packID)
	if err != nil {
		return nil, errExportNotFound
	}
	if build.IsShaurma {
		return nil, errExportForbidden
	}
	gameDir := a.packRootDir(packID)
	if gameDir == "" {
		return nil, errExportNotFound
	}
	return export.ListCandidateEntries(gameDir, folder)
}

// ExportPack експортує збірку у обрані формати.
func (a *App) ExportPack(req ExportPackRequest) (ExportPackResult, error) {
	build, err := a.resolveLaunchBuild(req.PackID)
	if err != nil {
		return ExportPackResult{}, err
	}
	if err := a.packSourceErr(req.PackID); err != nil {
		return ExportPackResult{}, err
	}
	if build.IsShaurma {
		return ExportPackResult{}, errExportForbidden
	}
	gameDir := a.packRootDir(req.PackID)
	if gameDir == "" {
		return ExportPackResult{}, errExportNotFound
	}
	if _, err := os.Stat(gameDir); err != nil {
		return ExportPackResult{}, err
	}
	if strings.TrimSpace(req.Name) == "" {
		return ExportPackResult{}, errExportName
	}
	if len(req.Formats) == 0 {
		return ExportPackResult{}, errExportFormat
	}
	if req.OutDir == "" {
		return ExportPackResult{}, errExportOutDir
	}
	if req.Version == "" {
		req.Version = "1.0.0"
	}

	targets := make([]string, 0, len(req.Formats))
	for _, f := range req.Formats {
		targets = append(targets, filepath.Join(req.OutDir, exportTargetName(req.Name, f)))
	}

	if !req.Force {
		var conflicts []string
		for _, t := range targets {
			if _, err := os.Stat(t); err == nil {
				conflicts = append(conflicts, t)
			}
		}
		if len(conflicts) > 0 {
			return ExportPackResult{Conflicts: conflicts}, nil
		}
	} else {
		for _, t := range targets {
			_ = os.Remove(t)
		}
	}

	if err := a.syncSourcesForExport(req.PackID); err != nil {
		return ExportPackResult{}, err
	}

	progress := func(p export.Progress) {
		a.emit("export:progress", map[string]any{
			"packId":   req.PackID,
			"stage":    p.Stage,
			"current":  p.Current,
			"total":    p.Total,
			"fileName": p.FileName,
			"modName":  p.ModName,
			"iconUrl":  p.IconURL,
			"percent":  p.Percent,
		})
	}

	resolveFn := func(hashes []string) (map[string]export.ResolvedFile, error) {
		versions, err := a.modrinth.GetVersionsByHashes512(hashes)
		if err != nil {
			return nil, err
		}
		projToVer := map[string]string{}
		for _, v := range versions {
			if v.ProjectID != "" && v.ID != "" {
				projToVer[v.ProjectID] = v.ID
			}
		}
		projIDs := make([]string, 0, len(projToVer))
		for id := range projToVer {
			projIDs = append(projIDs, id)
		}
		projects := map[string]*api.ModrinthProjectInfo{}
		if len(projIDs) > 0 {
			if ps, perr := a.modrinth.GetProjectsBatch(projIDs); perr == nil {
				projects = ps
			}
		}
		out := map[string]export.ResolvedFile{}
		for h, v := range versions {
			for _, f := range v.Files {
				if f.Sha512 != h {
					continue
				}
				r := export.ResolvedFile{
					URL:    f.URL,
					Sha1:   f.Sha1,
					Sha512: f.Sha512,
					Size:   f.Size,
				}
				if p, ok := projects[v.ProjectID]; ok {
					r.ModName = p.Title
					r.IconURL = p.IconURL
				}
				out[h] = r
				break
			}
		}
		return out, nil
	}

	done := make(chan ExportPackResult, 1)
	errCh := make(chan error, 1)
	go func() {
		defer crashguard.Recover("ExportPack")
		res, err := export.Export(gameDir, req.OutDir, export.ExportRequest{
			Name:         req.Name,
			Version:      req.Version,
			Summary:      req.Summary,
			Formats:      req.Formats,
			Included:     req.Included,
			Excluded:     req.Excluded,
			Dependencies: mrpackDependencies(build.Loader, build.MCVersion, build.LoaderVersion),
			Author:       req.Author,
			CFResolver:   cfExportAdapter{a.cfClient()},
			Generated:    a.exportRulesFiles(req.PackID),
		}, resolveFn, progress)
		if err != nil {
			a.emit("export:error", map[string]string{"packId": req.PackID, "message": err.Error()})
			errCh <- err
			return
		}
		a.emit("export:done", map[string]any{"packId": req.PackID, "files": res.Files})
		done <- ExportPackResult{Files: res.Files}
	}()

	select {
	case res := <-done:
		return res, nil
	case err := <-errCh:
		return ExportPackResult{}, err
	}
}

// exportTargetName — ім'я цільового файлу для формату (той самий, що internal/export пише на диск).
func exportTargetName(name, format string) string {
	if format == "curseforge" {
		return export.SanitizeName(name) + "-curseforge.zip"
	}
	return export.SanitizeName(name) + "." + format
}

// cfExportAdapter адаптує custompack.CurseForgeClient.
type cfExportAdapter struct {
	c *custompack.CurseForgeClient
}

func (a cfExportAdapter) ResolveFingerprints(fingerprints []string) (map[string]export.CFResolvedFile, error) {
	if a.c == nil {
		return nil, nil
	}
	matches, err := a.c.ResolveFingerprints(fingerprints)
	if err != nil {
		return nil, err
	}
	if len(matches) == 0 {
		return map[string]export.CFResolvedFile{}, nil
	}
	out := make(map[string]export.CFResolvedFile, len(matches))
	for fp, m := range matches {
		out[fp] = export.CFResolvedFile{
			ProjectID: m.ProjectID,
			FileID:    m.FileID,
			ModName:   m.FileName,
		}
	}
	return out, nil
}

// mrpackDependencies будує dependencies для modrinth.index.json з лоадера/версії збірки.
func mrpackDependencies(loader, mcVersion, loaderVersion string) map[string]string {
	deps := map[string]string{}
	if mcVersion != "" {
		deps["minecraft"] = mcVersion
	}
	switch strings.ToLower(loader) {
	case "fabric":
		if loaderVersion != "" {
			deps["fabric-loader"] = loaderVersion
		}
	case "quilt":
		if loaderVersion != "" {
			deps["quilt-loader"] = loaderVersion
		}
	case "forge":
		if loaderVersion != "" {
			deps["forge"] = loaderVersion
		}
	case "neoforge":
		if loaderVersion != "" {
			deps["neoforge"] = loaderVersion
		}
	}
	return deps
}

var (
	errExportName      = errString("назва експорту порожня")
	errExportFormat    = errString("не обрано жодного формату експорту")
	errExportOutDir    = errString("тека призначення не вказана")
	errExportNotFound  = errString("збірку не знайдено")
	errExportForbidden = errString("експорт офіційних Shaurma-збірок заборонено")
)

// packRootDir повертає теку гри збірки (.minecraft) для будь-якої збірки (кастомна чи Shaurma).
func (a *App) packRootDir(packID string) string {
	if packID == "" {
		return ""
	}
	if _, err := a.resolveLaunchBuild(packID); err != nil {
		return ""
	}
	return a.gameDir(packID)
}

type errString string

func (e errString) Error() string { return string(e) }

// GetExportSettings повертає збережений JSON параметрів останнього експорту для збірки.
func (a *App) GetExportSettings(packID string) string {
	if packID == "" {
		return ""
	}
	st := a.cfg.Store()
	if st == nil {
		return ""
	}
	data, ok, err := st.LoadExportSettings(packID)
	if err != nil || !ok {
		return ""
	}
	return data
}

// Мовчки нічого не робить, якщо БД недоступна.
func (a *App) SaveExportSettings(packID, data string) error {
	if packID == "" {
		return nil
	}
	st := a.cfg.Store()
	if st == nil {
		return nil
	}
	return st.SaveExportSettings(packID, data)
}
