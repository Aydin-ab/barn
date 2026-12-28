package model

import (
	"math"
	"math/big"
	"time"
)

// Dict is Python's dict: an ordered mapping, for TASK.md's frontmatter, session extras, event data and every
// to_dict/to_json result, whose key order is part of Barn's output.
//
// Values are the plain values JSON and YAML give: nil, bool, int, *big.Int, float64, string, Date,
// time.Time, []any and *Dict. Keys are comparable plain values, nearly always strings. A nil *Dict reads
// as empty.
type Dict struct {
	items []Item
	index map[any]int
}

// Item is one key and its value.
type Item struct {
	Key   any
	Value any
}

// NewDict builds a Dict from alternating keys and values.
func NewDict(pairs ...any) *Dict {
	if len(pairs)%2 != 0 {
		panic("model.NewDict: odd number of arguments")
	}
	d := &Dict{}
	for i := 0; i < len(pairs); i += 2 {
		d.Set(pairs[i], pairs[i+1])
	}
	return d
}

// Set sets key to value. A new key goes last, and an existing one keeps its place.
func (d *Dict) Set(key, value any) {
	if d.index == nil {
		d.index = map[any]int{}
	}
	if i, ok := d.index[hashKey(key)]; ok {
		d.items[i].Value = value
		return
	}
	d.index[hashKey(key)] = len(d.items)
	d.items = append(d.items, Item{key, value})
}

// Lookup is key's value and whether key is there.
func (d *Dict) Lookup(key any) (any, bool) {
	if d == nil {
		return nil, false
	}
	i, ok := d.index[hashKey(key)]
	if !ok {
		return nil, false
	}
	return d.items[i].Value, true
}

// Get is key's value, or nil, as Python's dict.get.
func (d *Dict) Get(key any) any {
	v, _ := d.Lookup(key)
	return v
}

// Has reports whether key is there.
func (d *Dict) Has(key any) bool {
	_, ok := d.Lookup(key)
	return ok
}

// Delete removes key if it's there.
func (d *Dict) Delete(key any) {
	if d == nil {
		return
	}
	i, ok := d.index[hashKey(key)]
	if !ok {
		return
	}
	d.items = append(d.items[:i], d.items[i+1:]...)
	delete(d.index, hashKey(key))
	for j := i; j < len(d.items); j++ {
		d.index[hashKey(d.items[j].Key)] = j
	}
}

// Len is the number of keys.
func (d *Dict) Len() int {
	if d == nil {
		return 0
	}
	return len(d.items)
}

// Keys are the keys in order.
func (d *Dict) Keys() []any {
	keys := make([]any, d.Len())
	for i := range keys {
		keys[i] = d.items[i].Key
	}
	return keys
}

// Items are the keys and values in order. Changing the slice doesn't change the Dict.
func (d *Dict) Items() []Item {
	if d == nil {
		return nil
	}
	return append([]Item(nil), d.items...)
}

// Copy is a shallow copy, as Python's dict(d).
func (d *Dict) Copy() *Dict {
	out := &Dict{}
	for _, it := range d.Items() {
		out.Set(it.Key, it.Value)
	}
	return out
}

// hashKey makes keys Python treats as equal the same: True and 1, 2.0 and 2.
func hashKey(key any) any {
	switch k := key.(type) {
	case bool:
		if k {
			return 1
		}
		return 0
	case float64:
		if k == math.Trunc(k) && math.Abs(k) < 1<<62 {
			return int(k)
		}
	case *big.Int:
		if k.IsInt64() {
			return int(k.Int64())
		}
		return "\x00big:" + k.String()
	}
	return key
}

// Equal compares plain values as Python's == does for them: dicts by keys and values, not order.
func Equal(a, b any) bool {
	switch a := a.(type) {
	case *Dict:
		b, ok := b.(*Dict)
		if !ok || a.Len() != b.Len() {
			return false
		}
		for _, it := range a.Items() {
			v, ok := b.Lookup(it.Key)
			if !ok || !Equal(it.Value, v) {
				return false
			}
		}
		return true
	case []any:
		b, ok := b.([]any)
		if !ok || len(a) != len(b) {
			return false
		}
		for i := range a {
			if !Equal(a[i], b[i]) {
				return false
			}
		}
		return true
	case []string:
		b, ok := b.([]string)
		if !ok || len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	case time.Time:
		b, ok := b.(time.Time)
		return ok && a.Equal(b) && (a.Location() == Naive) == (b.Location() == Naive)
	case *big.Int:
		b, ok := b.(*big.Int)
		return ok && a.Cmp(b) == 0
	case float64:
		switch b := b.(type) {
		case float64:
			return a == b
		case int:
			return a == float64(b)
		}
		return false
	case int:
		if f, ok := b.(float64); ok {
			return float64(a) == f
		}
	}
	defer func() { _ = recover() }()
	return a == b
}
