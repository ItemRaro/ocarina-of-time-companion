package gamedata

// The "detect" rules of data/save-mapping.json (port of Boomerang Tracker's
// src/gamedata/detect.ts):
//
//	{"name": "IsGet.Item_Hookshot"}        set if the value is true / > 0
//	{"key": "0x9DC9D979", "gte": 2}        numeric comparison (gte, lte, eq)
//	{"name": "X", "index": 17}             one element of an array value
//	{"b64": "0x3F93661D8E17C1D0"}          a 64-bit key is set
//	{"any": [...]} / {"all": [...]}        combinations
//	{"count": [...], "gte": 3}             at least N of the sub-rules
//	{"sum": ["A", "B"], "gte": 2}          sum of numeric values
//	{"always": true}                       owned from the start

import (
	"encoding/json"
	"strconv"
	"strings"
)

type Rule struct {
	Name   string          `json:"name,omitempty"`
	Key    string          `json:"key,omitempty"`
	Index  *int            `json:"index,omitempty"`
	Gte    *float64        `json:"gte,omitempty"`
	Lte    *float64        `json:"lte,omitempty"`
	Eq     json.RawMessage `json:"eq,omitempty"`
	In     []string        `json:"in,omitempty"`
	B64    string          `json:"b64,omitempty"`
	Any    []Rule          `json:"any,omitempty"`
	All    []Rule          `json:"all,omitempty"`
	Count  []Rule          `json:"count,omitempty"`
	Sum    []string        `json:"sum,omitempty"`
	Always *bool           `json:"always,omitempty"`
}

type State string

const (
	Yes     State = "yes"
	No      State = "no"
	Unknown State = "unknown"
)

func (r Rule) Hash() uint32 {
	if r.Key != "" {
		v, _ := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(r.Key), "0x"), 16, 32)
		return uint32(v)
	}
	return Murmur3(r.Name)
}

func ParseB64(s string) uint64 {
	v, _ := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(s), "0x"), 16, 64)
	return v
}

func (g *GameData) Read(r Rule) (Value, bool) {
	e, ok := g.Entries[r.Hash()]
	if !ok {
		return nil, false
	}
	if r.Index != nil {
		arr, ok := e.Value.([]Value)
		if !ok || *r.Index < 0 || *r.Index >= len(arr) {
			return nil, false
		}
		return arr[*r.Index], true
	}
	return e.Value, true
}

func Number(v Value) (float64, bool) {
	switch x := v.(type) {
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case int64:
		return float64(x), true
	case float64:
		return x, true
	}
	return 0, false
}

func (r Rule) Evaluate(g *GameData) State {
	switch {
	case r.Always != nil:
		if *r.Always {
			return Yes
		}
		return No
	case r.B64 != "":
		if g.Bool64[ParseB64(r.B64)] {
			return Yes
		}
		return No
	case r.Any != nil:
		out := No
		for _, s := range r.Any {
			switch s.Evaluate(g) {
			case Yes:
				return Yes
			case Unknown:
				out = Unknown
			}
		}
		return out
	case r.All != nil:
		out := Yes
		for _, s := range r.All {
			switch s.Evaluate(g) {
			case No:
				return No
			case Unknown:
				out = Unknown
			}
		}
		return out
	case r.Count != nil:
		yes, unknown := 0, 0
		for _, s := range r.Count {
			switch s.Evaluate(g) {
			case Yes:
				yes++
			case Unknown:
				unknown++
			}
		}
		need := 0
		if r.Gte != nil {
			need = int(*r.Gte)
		}
		if yes >= need {
			return Yes
		}
		if yes+unknown >= need {
			return Unknown
		}
		return No
	case r.Sum != nil:
		total := 0.0
		for _, n := range r.Sum {
			v, ok := g.Read(Rule{Name: n})
			if !ok {
				return Unknown
			}
			f, _ := Number(v)
			total += f
		}
		if r.Gte != nil && total >= *r.Gte {
			return Yes
		}
		return No
	}
	v, ok := g.Read(r)
	if !ok {
		return Unknown
	}
	if len(r.Eq) > 0 {
		return boolState(equals(v, r.Eq))
	}
	if r.In != nil {
		n, isNum := v.(int64)
		for _, s := range r.In {
			if isNum && uint32(n) == Murmur3(s) {
				return Yes
			}
		}
		return No
	}
	if r.Gte != nil || r.Lte != nil {
		n, ok := Number(v)
		if !ok || (r.Gte != nil && n < *r.Gte) || (r.Lte != nil && n > *r.Lte) {
			return No
		}
		return Yes
	}
	n, _ := Number(v)
	return boolState(n > 0)
}

// equals is JavaScript's ===, as in Boomerang: a boolean only equals a boolean,
// a number only a number, and a string names an enum value (its murmur3 hash).
func equals(v Value, raw json.RawMessage) bool {
	var want any
	if json.Unmarshal(raw, &want) != nil {
		return false
	}
	switch w := want.(type) {
	case bool:
		b, ok := v.(bool)
		return ok && b == w
	case string:
		n, ok := v.(int64)
		return ok && uint32(n) == Murmur3(w)
	case float64:
		if _, isBool := v.(bool); isBool {
			return false
		}
		n, ok := Number(v)
		return ok && n == w
	}
	return false
}

func boolState(b bool) State {
	if b {
		return Yes
	}
	return No
}

// CounterRule: counter categories (Big Poes, bean spots).
type CounterRule struct {
	Value   *Rule    `json:"value,omitempty"`
	CountOf []Rule   `json:"countOf,omitempty"`
	SumOf   []string `json:"sumOf,omitempty"`
	Cap     *int     `json:"cap,omitempty"`
}

// Evaluate: the counter's value, or false when a key it needs is missing.
func (c CounterRule) Evaluate(g *GameData) (int, bool) {
	n := 0
	switch {
	case c.Value != nil:
		v, ok := g.Read(*c.Value)
		if !ok {
			return 0, false
		}
		f, _ := Number(v)
		n = int(f)
	case c.CountOf != nil:
		for _, r := range c.CountOf {
			switch r.Evaluate(g) {
			case Unknown:
				return 0, false
			case Yes:
				n++
			}
		}
	case c.SumOf != nil:
		for _, name := range c.SumOf {
			if v, ok := g.Read(Rule{Name: name}); ok {
				f, _ := Number(v)
				n += int(f)
			}
		}
	default:
		return 0, false // sumPattern needs the key-name list, which isn't shipped
	}
	if c.Cap != nil && n > *c.Cap {
		n = *c.Cap
	}
	return n, true
}
