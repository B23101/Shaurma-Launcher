package main

import (
	"encoding/json"
	"fmt"

	"shaurma-launcher-backend/internal/localpath"
)

// bridgePathArgs — методи мосту, що приймають шлях до файлу чи теки, і номери цих аргументів.
// Кожен такий аргумент перевіряє localpath.Check ще до виклику методу.
var bridgePathArgs = map[string][]int{
	"ActivateAccessFromFile":    {0},
	"SetFolderPath":             {1},
	"SetAppDir":                 {0},
	"OpenFolder":                {0},
	"RevealPath":                {0},
	"LoadLanguageFile":          {0},
	"LoadFontFile":              {0},
	"GetWardrobeTextureDataURL": {0},
	"MigrateIconDataURL":        {0},
	"InspectJava":               {0},
	"DetectModpackArchive":      {0},
	"ImportModpackArchive":      {0, 4},
	"AddModSource":              {2},
	"AddModFolder":              {1},
	"InspectModFolder":          {1},
	"CheckModpackFiles":         {0},
	"DetectServerCore":          {0},
	"AddServerFromFolder":       {0},
	"DetectNetworkFolder":       {0},
	"ImportNetworkFolder":       {0},
	"PreviewShaurmbundle":       {0},
	"ImportShaurmbundleFile":    {0},
	"PreviewShaurmpack":         {0},
	"ImportShaurmpackFile":      {0, 3},
	"StartShaurmpackImport":     {0},
}

// bridgePathGuard відкидає виклик, якщо аргумент-шлях не є локальним абсолютним шляхом.
func bridgePathGuard(method string, rawArgs []json.RawMessage) error {
	for _, i := range bridgePathArgs[method] {
		if i >= len(rawArgs) {
			continue
		}
		var p string
		if err := json.Unmarshal(rawArgs[i], &p); err != nil {
			return fmt.Errorf("%s: аргумент %d має бути шляхом", method, i)
		}
		if err := localpath.Check(p); err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
	}
	return nil
}
