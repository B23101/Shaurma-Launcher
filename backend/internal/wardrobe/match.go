package wardrobe

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"

	"shaurma-launcher-backend/internal/model"
)

// currentLook — скін і плащ Mojang, які зараз стоять на акаунті. Cape порожній, якщо плаща немає.
type currentLook struct {
	Skin, Cape []byte
	CapeURL    string
	Slim       bool
}

// SameTexture порівнює зображення за пікселями: сервер скінів може зберегти той самий PNG іншими байтами.
func SameTexture(a, b []byte) bool {
	if bytes.Equal(a, b) {
		return true
	}
	x, okX := decodeTexture(a)
	y, okY := decodeTexture(b)
	if !okX || !okY || x.Bounds().Size() != y.Bounds().Size() {
		return false
	}
	bx, by := x.Bounds(), y.Bounds()
	for j := 0; j < bx.Dy(); j++ {
		for i := 0; i < bx.Dx(); i++ {
			p := color.NRGBAModel.Convert(x.At(bx.Min.X+i, bx.Min.Y+j)).(color.NRGBA)
			q := color.NRGBAModel.Convert(y.At(by.Min.X+i, by.Min.Y+j)).(color.NRGBA)
			if p != q && (p.A != 0 || q.A != 0) {
				return false
			}
		}
	}
	return true
}

// decodeTexture читає PNG; скіни й плащі не бувають більшими за 2048 пікселів.
func decodeTexture(b []byte) (image.Image, bool) {
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width > 2048 || cfg.Height > 2048 {
		return nil, false
	}
	img, err := png.Decode(bytes.NewReader(b))
	return img, err == nil
}

// matchPreset повертає ID пресета, який збігається зі скіном, типом рук і плащем акаунта.
func matchPreset(presets []model.SkinPreset, look currentLook, capeMatch CapeMatcher) string {
	for _, p := range presets {
		if p.SlimArms != look.Slim {
			continue
		}
		skin, err := os.ReadFile(p.SkinPath)
		if err != nil || !SameTexture(skin, look.Skin) {
			continue
		}
		if capeMatch == nil && p.CapeSystem == "shaurma" {
			continue
		}
		if capeMatch != nil {
			if decided, ok := capeMatch(p); decided {
				if !ok {
					continue
				}
				if p.CapeSystem == "shaurma" {
					return p.ID
				}
			}
		}
		if sameMojangCape(p, look) {
			return p.ID
		}
	}
	return ""
}

func sameMojangCape(p model.SkinPreset, look currentLook) bool {
	if p.CapePath == "" || look.CapeURL == "" {
		return p.CapePath == "" && look.CapeURL == ""
	}
	if p.CapeURL == look.CapeURL {
		return true
	}
	cape, err := os.ReadFile(p.CapePath)
	return err == nil && len(look.Cape) > 0 && SameTexture(cape, look.Cape)
}
