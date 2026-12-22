package checklist

import (
	"fmt"
	"strings"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/gamedata"
)

// KeyLabels: key -> the checklist rows whose rule reads it.
func (c *Checklist) KeyLabels() map[string]string {
	out := map[string]string{}
	add := func(key, label string) {
		if out[key] == "" {
			out[key] = label
		} else if !strings.Contains(out[key], label) {
			out[key] += "; " + label
		}
	}
	var walk func(r *gamedata.Rule, label string)
	walk = func(r *gamedata.Rule, label string) {
		if r == nil {
			return
		}
		switch {
		case r.B64 != "":
			add(fmt.Sprintf("0x%016X", gamedata.ParseB64(r.B64)), label)
		case r.Name != "" || r.Key != "":
			add(fmt.Sprintf("0x%08X", r.Hash()), label)
		}
		for _, s := range [][]gamedata.Rule{r.Any, r.All, r.Count} {
			for i := range s {
				walk(&s[i], label)
			}
		}
	}
	for _, cat := range c.Categories {
		for _, it := range cat.Items {
			if m, ok := c.Entries[it.ID]; ok {
				walk(m.Detect, cat.Label+": "+it.Name)
			}
		}
	}
	return out
}
