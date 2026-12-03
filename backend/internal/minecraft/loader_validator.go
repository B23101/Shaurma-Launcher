package minecraft

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/prismmeta"
)

// LoaderValidator перевіряє існування версій лоадерів перед встановленням.
type LoaderValidator struct {
	client *http.Client
	prism  *prismmeta.Client

	fetchMu    sync.Mutex
	fetchCache map[string]cachedFetch
}

// cachedFetch — кешоване тіло однієї мета-відповіді.
type cachedFetch struct {
	body []byte
	at   time.Time
}

// validatorFetchTTL — термін життя кешу мета-відповідей валідатора.
const validatorFetchTTL = 30 * time.Minute

func NewLoaderValidator() *LoaderValidator {
	return &LoaderValidator{
		client: &http.Client{
			Timeout: 15 * time.Second,
		},
		prism:      prismmeta.NewClient(),
		fetchCache: map[string]cachedFetch{},
	}
}

// ValidateLoaderVersion перевіряє, чи існує вказана версія лоадера для вказаної версії Minecraft.
func (v *LoaderValidator) ValidateLoaderVersion(loader, mcVersion, loaderVersion string) error {
	switch strings.ToLower(loader) {
	case "vanilla", "":
		return nil
	case "fabric":
		return v.validateFabricVersion(mcVersion, loaderVersion)
	case "quilt":
		return v.validateQuiltVersion(mcVersion, loaderVersion)
	case "forge":
		return v.validateForgeVersion(mcVersion, loaderVersion)
	case "neoforge":
		return v.validateNeoForgeVersion(mcVersion, loaderVersion)
	default:
		return fmt.Errorf("непідтримуваний лоадер: %s", loader)
	}
}

// validateFabricVersion перевіряє існування версії Fabric через мета-API.
func (v *LoaderValidator) validateFabricVersion(mcVersion, loaderVersion string) error {
	if loaderVersion == "" || loaderVersion == "recommended" || loaderVersion == "latest" {
		return nil
	}

	for _, baseURL := range fabricMetaURLs {
		url := baseURL + mcVersion
		body, err := v.fetchWithRetry(url, 2)
		if err != nil {
			continue
		}

		var entries []struct {
			Loader struct {
				Version string `json:"version"`
			} `json:"loader"`
		}
		if err := json.Unmarshal(body, &entries); err != nil {
			continue
		}

		for _, e := range entries {
			if e.Loader.Version == loaderVersion {
				return nil
			}
		}

		return v.buildLoaderNotFoundError("Fabric", mcVersion, loaderVersion, entries)
	}

	return fmt.Errorf("не вдалося перевірити існування Fabric %s для Minecraft %s (мережева помилка)", loaderVersion, mcVersion)
}

// validateQuiltVersion перевіряє існування версії Quilt (той самий протокол, що Fabric).
func (v *LoaderValidator) validateQuiltVersion(mcVersion, loaderVersion string) error {
	if loaderVersion == "" || loaderVersion == "recommended" || loaderVersion == "latest" {
		return nil
	}

	for _, baseURL := range quiltMetaURLs {
		url := baseURL + mcVersion
		body, err := v.fetchWithRetry(url, 2)
		if err != nil {
			continue
		}

		var entries []struct {
			Loader struct {
				Version string `json:"version"`
			} `json:"loader"`
		}
		if err := json.Unmarshal(body, &entries); err != nil {
			continue
		}

		for _, e := range entries {
			if e.Loader.Version == loaderVersion {
				return nil
			}
		}

		return v.buildLoaderNotFoundError("Quilt", mcVersion, loaderVersion, entries)
	}

	return fmt.Errorf("не вдалося перевірити існування Quilt %s для Minecraft %s (мережева помилка)", loaderVersion, mcVersion)
}

// validateForgeVersion перевіряє існування версії Forge.
func (v *LoaderValidator) validateForgeVersion(mcVersion, loaderVersion string) error {
	if loaderVersion == "" || loaderVersion == "recommended" || loaderVersion == "latest" {
		return nil
	}

	entries, err := v.prism.Index(prismmeta.UIDForge)
	if err == nil {
		compatible := prismmeta.FilterByMinecraft(entries, mcVersion)
		for _, e := range compatible {
			if e.Version == loaderVersion {
				return nil
			}
		}
		if len(compatible) == 0 {
			return fmt.Errorf("Forge не підтримує Minecraft %s (версія %s не знайдена у Prism-meta)", mcVersion, loaderVersion)
		}
		return v.buildPrismLoaderNotFoundError("Forge", mcVersion, loaderVersion, compatible)
	}

	return v.validateForgeVersionMaven(mcVersion, loaderVersion)
}

func (v *LoaderValidator) validateForgeVersionMaven(mcVersion, loaderVersion string) error {
	if loaderVersion == "" || loaderVersion == "recommended" || loaderVersion == "latest" {
		return nil
	}

	fullVersion := mcVersion + "-" + loaderVersion

	for _, baseURL := range forgeMavenURLs {
		url := baseURL + "maven-metadata.xml"
		body, err := v.fetchWithRetry(url, 2)
		if err != nil {
			continue
		}

		var meta struct {
			Versioning struct {
				Versions struct {
					Version []string `xml:"version"`
				} `xml:"versions"`
			} `xml:"versioning"`
		}
		if err := xml.Unmarshal(body, &meta); err != nil {
			continue
		}

		for _, v := range meta.Versioning.Versions.Version {
			if v == fullVersion {
				return nil
			}
		}

		var available []string
		prefix := mcVersion + "-"
		for _, v := range meta.Versioning.Versions.Version {
			if strings.HasPrefix(v, prefix) {
				forgeVer := strings.TrimPrefix(v, prefix)
				if !strings.Contains(forgeVer, "-") {
					available = append(available, forgeVer)
				}
			}
		}

		if len(available) == 0 {
			return fmt.Errorf("Forge не підтримує Minecraft %s (версія %s не знайдена у Maven)", mcVersion, loaderVersion)
		}

		if len(available) > 5 {
			available = available[len(available)-5:]
		}
		return fmt.Errorf("Forge версія %s не існує для Minecraft %s.\nОстанні доступні версії: %s",
			loaderVersion, mcVersion, strings.Join(available, ", "))
	}

	return fmt.Errorf("не вдалося перевірити існування Forge %s для Minecraft %s (мережева помилка)", loaderVersion, mcVersion)
}

// validateNeoForgeVersion перевіряє існування версії NeoForge через мета-сервер Prism Launcher.
func (v *LoaderValidator) validateNeoForgeVersion(mcVersion, loaderVersion string) error {
	if loaderVersion == "" || loaderVersion == "recommended" || loaderVersion == "latest" {
		return nil
	}

	entries, err := v.prism.Index(prismmeta.UIDNeoForge)
	if err == nil {
		compatible := prismmeta.FilterByMinecraft(entries, mcVersion)
		for _, e := range compatible {
			if e.Version == loaderVersion {
				return nil
			}
		}
		if len(compatible) == 0 {
			return fmt.Errorf("NeoForge не підтримує Minecraft %s (версія %s не знайдена у Prism-meta)", mcVersion, loaderVersion)
		}
		return v.buildPrismLoaderNotFoundError("NeoForge", mcVersion, loaderVersion, compatible)
	}

	return v.validateNeoForgeVersionMaven(mcVersion, loaderVersion)
}

// validateNeoForgeVersionMaven — колишній шлях валідації NeoForge через maven-metadata.xml.
func (v *LoaderValidator) validateNeoForgeVersionMaven(mcVersion, loaderVersion string) error {
	if loaderVersion == "" || loaderVersion == "recommended" || loaderVersion == "latest" {
		return nil
	}

	legacy := neoforgeUsesForgeArtifact(mcVersion, loaderVersion)
	var bases []string
	if legacy {
		bases = []string{neoMavenForge, neoMaven}
	} else {
		bases = []string{neoMaven, neoMavenForge}
	}

	var prefix string
	if legacy {
		prefix = mcVersion + "-"
	} else {
		parts := strings.SplitN(mcVersion, ".", 2)
		prefix = mcVersion
		if len(parts) == 2 {
			prefix = parts[1] + "."
		}
	}

	var lastAvailable []string
	parsedAny := false
	for _, baseURL := range bases {
		url := baseURL + "maven-metadata.xml"
		body, err := v.fetchWithRetry(url, 2)
		if err != nil {
			continue
		}

		var meta struct {
			Versioning struct {
				Versions struct {
					Version []string `xml:"version"`
				} `xml:"versions"`
			} `xml:"versioning"`
		}
		if err := xml.Unmarshal(body, &meta); err != nil {
			continue
		}
		parsedAny = true

		found := false
		var available []string
		for _, ver := range meta.Versioning.Versions.Version {
			if !strings.HasPrefix(ver, prefix) {
				continue
			}
			available = append(available, ver)
			if ver == loaderVersion || ver == mcVersion+"-"+loaderVersion {
				found = true
			}
		}
		if found {
			return nil
		}
		if len(available) > 0 {
			lastAvailable = available
			break
		}
	}

	if !parsedAny {
		return fmt.Errorf("не вдалося перевірити існування NeoForge %s для Minecraft %s (мережева помилка)", loaderVersion, mcVersion)
	}
	if len(lastAvailable) == 0 {
		return fmt.Errorf("NeoForge не підтримує Minecraft %s (версія %s не знайдена у Maven)", mcVersion, loaderVersion)
	}
	if len(lastAvailable) > 5 {
		lastAvailable = lastAvailable[len(lastAvailable)-5:]
	}
	return fmt.Errorf("NeoForge версія %s не існує для Minecraft %s.\nОстанні доступні версії: %s",
		loaderVersion, mcVersion, strings.Join(lastAvailable, ", "))
}

// buildPrismLoaderNotFoundError створює детальне повідомлення про помилку з переліком доступних версій.
func (v *LoaderValidator) buildPrismLoaderNotFoundError(loaderName, mcVersion, requestedVersion string, compatible []prismmeta.IndexEntry) error {
	n := len(compatible)
	if n > 5 {
		n = 5
	}
	names := make([]string, 0, n)
	for _, e := range compatible[:n] {
		names = append(names, e.Version)
	}
	return fmt.Errorf("%s версія %s не існує для Minecraft %s.\nОстанні доступні версії: %s",
		loaderName, requestedVersion, mcVersion, strings.Join(names, ", "))
}

// buildLoaderNotFoundError створює детальне повідомлення про помилку з переліком доступних версій (як у Prism).
func (v *LoaderValidator) buildLoaderNotFoundError(loaderName, mcVersion, requestedVersion string, entries interface{}) error {
	var available []string

	switch loaderName {
	case "Fabric":
		if e, ok := entries.([]struct {
			Loader struct {
				Version string `json:"version"`
			} `json:"loader"`
		}); ok {
			for _, entry := range e {
				available = append(available, entry.Loader.Version)
			}
		}
	case "Quilt":
		if e, ok := entries.([]struct {
			Loader struct {
				Version string `json:"version"`
			} `json:"loader"`
		}); ok {
			for _, entry := range e {
				available = append(available, entry.Loader.Version)
			}
		}
	}

	if len(available) == 0 {
		return fmt.Errorf("%s не підтримує Minecraft %s (версія %s не знайдена)", loaderName, mcVersion, requestedVersion)
	}

	if len(available) > 5 {
		available = available[:5]
	}

	return fmt.Errorf("%s версія %s не існує для Minecraft %s.\nДоступні версії: %s",
		loaderName, requestedVersion, mcVersion, strings.Join(available, ", "))
}

// fetchWithRetry виконує HTTP-запит з retry логікою.
func (v *LoaderValidator) fetchWithRetry(url string, maxRetries int) ([]byte, error) {
	v.fetchMu.Lock()
	if e, ok := v.fetchCache[url]; ok && time.Since(e.at) < validatorFetchTTL {
		body := e.body
		v.fetchMu.Unlock()
		return body, nil
	}
	v.fetchMu.Unlock()

	var lastErr error
	for i := 0; i < maxRetries; i++ {
		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "ShaurmaLauncher/2.0 (+validator)")

		resp, err := v.client.Do(req)
		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(i+1) * 500 * time.Millisecond)
			continue
		}

		if resp.StatusCode != 200 {
			resp.Body.Close()
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			time.Sleep(time.Duration(i+1) * 500 * time.Millisecond)
			continue
		}

		buf := make([]byte, 0, 65536)
		tmp := make([]byte, 8192)
		for {
			n, e := resp.Body.Read(tmp)
			if n > 0 {
				buf = append(buf, tmp[:n]...)
			}
			if e != nil {
				break
			}
		}
		resp.Body.Close()
		v.fetchMu.Lock()
		v.fetchCache[url] = cachedFetch{body: buf, at: time.Now()}
		v.fetchMu.Unlock()
		return buf, nil
	}

	return nil, lastErr
}
