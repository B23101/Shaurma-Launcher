package worldedit

import (
	"errors"
	"math"
	"strconv"

	"shaurma-launcher-backend/internal/nbt"
)

// Місце гравця у світі й точка, де він відроджується.

const (
	verRespawnBox  = 4325 // 1.21.5: точка відродження лежить в окремому записі respawn
	verRespawnTurn = 4554 // 1.21.9: замість angle — yaw і pitch
	verSpawnDim    = 2566 // 1.16: точка відродження має вимір і поворот
)

const farAway = 30_000_000

func turnOf(c *nbt.Compound) (yaw, pitch float64) {
	if l := c.List("Rotation"); l != nil && len(l.Items) == 2 {
		y, _ := l.Items[0].(float32)
		p, _ := l.Items[1].(float32)
		// Гра накопичує оберти, людині зрозуміліше -180…180.
		return math.Remainder(float64(y), 360), float64(p)
	}
	return 0, 0
}

func decimal(v float64) string { return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) }

type respawn struct {
	on         bool
	dim        string
	x, y, z    int64
	yaw, pitch float64
	forced     bool
}

func respawnOf(c *nbt.Compound) respawn {
	r := respawn{dim: "minecraft:overworld"}
	float := func(c *nbt.Compound, k string) float64 { v, _ := c.Get(k).(float32); return float64(v) }
	if b := c.Compound("respawn"); b != nil {
		p, ok := b.Get("pos").([]int32)
		if !ok || len(p) != 3 {
			return r
		}
		r.on, r.x, r.y, r.z = true, int64(p[0]), int64(p[1]), int64(p[2])
		if d := b.Str("dimension"); d != "" {
			r.dim = d
		}
		r.yaw, r.pitch = float(b, "yaw"), float(b, "pitch")
		if b.Has("angle") {
			r.yaw = float(b, "angle")
		}
		n, _ := b.Int("forced")
		r.forced = n != 0
		return r
	}
	x, okX := c.Int("SpawnX")
	y, okY := c.Int("SpawnY")
	z, okZ := c.Int("SpawnZ")
	if !okX || !okY || !okZ {
		return r
	}
	r.on, r.x, r.y, r.z, r.yaw = true, x, y, z, float(c, "SpawnAngle")
	if d := c.Str("SpawnDimension"); d != "" {
		r.dim = d
	}
	n, _ := c.Int("SpawnForced")
	r.forced = n != 0
	return r
}

func bit(on bool) int8 {
	if on {
		return 1
	}
	return 0
}

func (r respawn) write(c *nbt.Compound) error {
	ver, _ := c.Int("DataVersion")
	box := c.Compound("respawn")
	fresh := ver >= verRespawnBox || box != nil
	if !r.on {
		c.Delete("respawn", "SpawnX", "SpawnY", "SpawnZ", "SpawnAngle", "SpawnDimension", "SpawnForced")
		return nil
	}
	if fresh {
		if box == nil {
			box = &nbt.Compound{}
		}
		box.Set("dimension", nbt.String(r.dim))
		box.Set("pos", []int32{int32(r.x), int32(r.y), int32(r.z)})
		if box.Has("angle") || ver < verRespawnTurn && !box.Has("yaw") {
			box.Set("angle", float32(r.yaw))
		} else {
			box.Set("yaw", float32(r.yaw))
			box.Set("pitch", float32(r.pitch))
		}
		box.Set("forced", bit(r.forced))
		c.Set("respawn", box)
		return nil
	}
	if ver < verSpawnDim && r.dim != "minecraft:overworld" {
		return errors.New("до версії 1.16 відроджуватись можна лише у Звичайному світі")
	}
	c.Set("SpawnX", int32(r.x))
	c.Set("SpawnY", int32(r.y))
	c.Set("SpawnZ", int32(r.z))
	c.Set("SpawnForced", bit(r.forced))
	if ver >= verSpawnDim {
		c.Set("SpawnDimension", nbt.String(r.dim))
		c.Set("SpawnAngle", float32(r.yaw))
	}
	return nil
}

func hasPitch(c *nbt.Compound) bool {
	ver, _ := c.Int("DataVersion")
	b := c.Compound("respawn")
	return b.Has("pitch") || ver >= verRespawnTurn && !b.Has("angle")
}

// placeFields — місце гравця та точка відродження як параметри для форми.
func (w World) placeFields(c *nbt.Compound) []Field {
	p, ok := posOf(c)
	if !ok {
		return nil
	}
	var dims []string
	for _, d := range w.Dims() {
		dims = append(dims, d.ID)
	}
	known := func(id string) []string {
		for _, d := range dims {
			if d == id {
				return dims
			}
		}
		return append([]string{id}, dims...)
	}
	yaw, pitch := turnOf(c)
	num := func(group, key string, v float64, lim int64) Field {
		return Field{Key: key, Group: group, Type: "float", Value: decimal(v), Min: -lim, Max: lim}
	}
	whole := func(key string, v, lim int64) Field {
		return Field{Key: key, Group: "respawn", Type: "int", Value: itoa(v), Min: -lim, Max: lim}
	}
	out := []Field{
		{Key: "pos.dim", Group: "place", Type: "enum", Value: dimOf(c), Options: known(dimOf(c))},
		num("place", "pos.x", p[0], farAway), num("place", "pos.y", p[1], 4096), num("place", "pos.z", p[2], farAway),
		num("place", "pos.yaw", yaw, 180), num("place", "pos.pitch", pitch, 90),
	}
	r := respawnOf(c)
	if !r.on { // нова точка починається там, де гравець стоїть
		r = respawn{dim: dimOf(c), x: int64(math.Floor(p[0])), y: int64(math.Floor(p[1])), z: int64(math.Floor(p[2])), yaw: math.Round(yaw), forced: true}
	}
	out = append(out,
		Field{Key: "spawn.on", Group: "respawn", Type: "bool", Value: strconv.FormatBool(r.on)},
		Field{Key: "spawn.dim", Group: "respawn", Type: "enum", Value: r.dim, Options: known(r.dim)},
		whole("spawn.x", r.x, farAway), whole("spawn.y", r.y, 4096), whole("spawn.z", r.z, farAway))
	if ver, _ := c.Int("DataVersion"); ver >= verSpawnDim {
		out = append(out, num("respawn", "spawn.yaw", math.Remainder(r.yaw, 360), 180))
	}
	if hasPitch(c) {
		out = append(out, num("respawn", "spawn.pitch", r.pitch, 90))
	}
	return append(out, Field{Key: "spawn.forced", Group: "respawn", Type: "bool", Value: strconv.FormatBool(r.forced)})
}

func isPlace(group string) bool { return group == "place" || group == "respawn" }

// setPlace записує змінені місце та точку відродження.
func setPlace(c *nbt.Compound, fields []Field, changes map[string]string) error {
	val, group := map[string]string{}, map[string]bool{}
	for _, f := range fields {
		if !isPlace(f.Group) {
			continue
		}
		v, ok := changes[f.Key]
		if !ok {
			val[f.Key] = f.Value
			continue
		}
		group[f.Group] = true
		bad := errors.New("недопустиме значення: " + v)
		switch f.Type {
		case "enum":
			ok = false
			for _, o := range f.Options {
				ok = ok || o == v
			}
		case "bool":
			_, err := strconv.ParseBool(v)
			ok = err == nil
		default:
			n, err := strconv.ParseFloat(v, 64)
			ok = err == nil && !math.IsNaN(n) && n >= float64(f.Min) && n <= float64(f.Max) && (f.Type != "int" || n == math.Trunc(n))
		}
		if !ok {
			return bad
		}
		val[f.Key] = v
	}
	n := func(k string) float64 { v, _ := strconv.ParseFloat(val[k], 64); return v }
	if group["place"] {
		standAt(c, val["pos.dim"], [3]float64{n("pos.x"), n("pos.y"), n("pos.z")})
		c.Set("Rotation", &nbt.List{Elem: nbt.TagFloat, Items: []any{float32(n("pos.yaw")), float32(n("pos.pitch"))}})
	}
	if group["respawn"] {
		return respawn{on: val["spawn.on"] == "true", dim: val["spawn.dim"], x: int64(n("spawn.x")), y: int64(n("spawn.y")), z: int64(n("spawn.z")),
			yaw: n("spawn.yaw"), pitch: n("spawn.pitch"), forced: val["spawn.forced"] == "true"}.write(c)
	}
	return nil
}

func standAt(c *nbt.Compound, dim string, pos [3]float64) {
	c.Set("Pos", &nbt.List{Elem: nbt.TagDouble, Items: []any{pos[0], pos[1], pos[2]}})
	c.Set("Motion", &nbt.List{Elem: nbt.TagDouble, Items: []any{0.0, 0.0, 0.0}})
	if _, old := c.Int("Dimension"); old {
		for n, id := range dimByNumber {
			if id == dim {
				c.Set("Dimension", int32(n))
			}
		}
	} else {
		c.Set("Dimension", nbt.String(dim))
	}
	if c.Has("FallDistance") {
		c.Set("FallDistance", float32(0))
	}
	if c.Has("fall_distance") {
		c.Set("fall_distance", float64(0))
	}
	// Інакше гра поверне гравця до транспорту чи ліжка.
	c.Delete("RootVehicle", "SleepingX", "SleepingY", "SleepingZ", "sleeping_pos")
}
