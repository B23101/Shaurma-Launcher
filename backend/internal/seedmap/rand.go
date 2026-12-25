// Package seedmap відтворює генерацію ванільної гри (1.18+) за seed: біоми поверхні та місця структур.
// Числові таблиці (profiles.json) взято зі штатного генератора даних гри; формули звірено зі справжніми світами.
package seedmap

import (
	"crypto/md5"
	"encoding/binary"
	"math/bits"
)

type random interface {
	next64() int64
	intn(n int32) int32
	float() float64
}

// legacy — java.util.Random.
type legacy struct{ s int64 }

func newLegacy(seed int64) *legacy { return &legacy{(seed ^ 0x5DEECE66D) & (1<<48 - 1)} }

func (r *legacy) bits(n uint) int32 {
	r.s = (r.s*0x5DEECE66D + 11) & (1<<48 - 1)
	return int32(r.s >> (48 - n))
}

func (r *legacy) next64() int64 { return int64(r.bits(32))<<32 + int64(r.bits(32)) }

func (r *legacy) intn(n int32) int32 {
	if n&(n-1) == 0 {
		return int32(int64(n) * int64(r.bits(31)) >> 31)
	}
	for {
		v := r.bits(31)
		m := v % n
		if v-m+(n-1) >= 0 {
			return m
		}
	}
}

func (r *legacy) float() float64 {
	return float64(int64(r.bits(26))<<27+int64(r.bits(27))) * 0x1p-53
}

func (r *legacy) float32() float32 { return float32(r.bits(24)) * 0x1p-24 }

func (r *legacy) skip(n int) {
	for range n {
		r.bits(32)
	}
}

type xoro struct{ lo, hi uint64 }

func mix13(v uint64) uint64 {
	v = (v ^ v>>30) * 0xBF58476D1CE4E5B9
	v = (v ^ v>>27) * 0x94D049BB133111EB
	return v ^ v>>31
}

func newXoro(seed int64) *xoro {
	lo := uint64(seed) ^ 0x6A09E667F3BCC909
	return fixXoro(mix13(lo), mix13(lo+0x9E3779B97F4A7C15))
}

func fixXoro(lo, hi uint64) *xoro {
	if lo|hi == 0 {
		return &xoro{0x9E3779B97F4A7C15, 0x6A09E667F3BCC909}
	}
	return &xoro{lo, hi}
}

func (r *xoro) next() uint64 {
	l, h := r.lo, r.hi
	out := bits.RotateLeft64(l+h, 17) + l
	h ^= l
	r.lo = bits.RotateLeft64(l, 49) ^ h ^ h<<21
	r.hi = bits.RotateLeft64(h, 28)
	return out
}

func (r *xoro) next64() int64 { return int64(r.next()) }

func (r *xoro) intn(n int32) int32 {
	m := uint64(uint32(r.next())) * uint64(n)
	if uint32(m) < uint32(n) {
		for t := -uint32(n) % uint32(n); uint32(m) < t; {
			m = uint64(uint32(r.next())) * uint64(n)
		}
	}
	return int32(m >> 32)
}

func (r *xoro) float() float64 { return float64(r.next()>>11) * 0x1p-53 }

// factory — позиційний генератор: окремий потік на кожну назву.
type factory struct{ lo, hi uint64 }

func (r *xoro) fork() factory { return factory{r.next(), r.next()} }

func (f factory) of(name string) *xoro {
	h := md5.Sum([]byte(name))
	return fixXoro(binary.BigEndian.Uint64(h[:8])^f.lo, binary.BigEndian.Uint64(h[8:])^f.hi)
}
