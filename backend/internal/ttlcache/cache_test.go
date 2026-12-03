package ttlcache

import (
	"testing"
	"time"
)

func TestCache(t *testing.T) {
	c := New[string, int](time.Hour, 3)
	c.Set("a", 1)
	c.Set("b", 2)
	if v, ok := c.Get("a"); !ok || v != 1 {
		t.Fatal("get")
	}
	c.Edit(func(k string, v *int) bool { *v *= 10; return k != "b" })
	if v, _ := c.Get("a"); v != 10 {
		t.Fatal("edit")
	}
	if _, ok := c.Get("b"); ok {
		t.Fatal("delete")
	}
	c.Set("c", 3)
	c.Set("d", 4)
	c.Set("e", 5)
	if _, ok := c.Get("a"); ok {
		t.Fatal("max not applied")
	}
	expired := New[string, int](-time.Second, 0)
	expired.Set("x", 1)
	if _, ok := expired.Get("x"); ok {
		t.Fatal("ttl")
	}
	expired.Prune()
	if len(expired.items) != 0 {
		t.Fatal("prune")
	}
}
