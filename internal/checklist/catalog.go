package checklist

// The catalog: everything about each checklist row that doesn't change while
// playing (age, area, how to get there, what it needs). The page loads it
// once from /api/catalog; the state pushed over SSE only carries what is done.
//
// Age, region, night and the requirements come from Boomerang Tracker's
// data/logic.json (MIT); rows it doesn't cover get their age from the
// category, the dungeon they are in, or the "where" text.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type logicLoc struct {
	Region string `json:"region"`
	Age    string `json:"age"`
	Needs  string `json:"needs"`
	Note   string `json:"note"`
	Night  bool   `json:"night"`
	Unsure bool   `json:"unsure"`
}

type logicData struct {
	Labels        map[string]string   `json:"labels"`
	Start         map[string]string   `json:"start"`
	Locations     map[string]logicLoc `json:"locations"`
	RegionAliases map[string]string   `json:"regionAliases"`
	Regions       map[string]struct {
		Exits map[string]string `json:"exits"`
	} `json:"regions"`
	Warps []struct {
		To    string `json:"to"`
		Needs string `json:"needs"`
	} `json:"warps"`
}

type CatalogItem struct {
	ID     string   `json:"id"`
	Number int      `json:"number,omitempty"`
	Title  string   `json:"title"`
	Area   string   `json:"area,omitempty"`
	Where  string   `json:"where,omitempty"`
	Note   string   `json:"note,omitempty"`
	Age    string   `json:"age"` // child, adult, both
	Night  bool     `json:"night,omitempty"`
	Needs  string   `json:"needs,omitempty"` // logic expression, ids translated by the page
	Icon   string   `json:"icon,omitempty"`
	Guess  bool     `json:"guess,omitempty"`
	Unsure bool     `json:"unsure,omitempty"`
	Route  []string `json:"route,omitempty"` // regions from the age's start, as far as the map knows
	Warp   string   `json:"warp,omitempty"`  // a warp song that lands in the region
	Hand   bool     `json:"hand,omitempty"`  // not read from the game: ticked by hand
}

type CatalogCategory struct {
	ID              string        `json:"id"`
	Label           string        `json:"label"`
	Kind            string        `json:"kind"`
	Note            string        `json:"note,omitempty"`
	Icon            string        `json:"icon"`
	Important       bool          `json:"important,omitempty"`
	CountsToward100 bool          `json:"countsToward100"`
	Max             int           `json:"max,omitempty"`
	Items           []CatalogItem `json:"items"`
}

// The cards the sidebar shows first, in this order.
var importantCategories = []string{"heart_pieces", "heart_containers", "gold_skulltulas", "magic_beans_planted",
	"great_fairies", "fairy_fountains", "grottos", "dungeons"}

var categoryIcons = map[string]string{
	"heart_pieces": "heart_piece", "heart_containers": "heart_container", "gold_skulltulas": "gold_skulltula",
	"magic_beans_planted": "magic_bean", "great_fairies": "great_fairy", "fairy_fountains": "fairy_fountain",
	"grottos": "grotto", "dungeons": "dungeon", "songs": "fairy_ocarina", "equipment": "kokiri_sword",
	"items": "boomerang", "key_items": "gerudo_membership_card", "masks": "mask", "bottles": "bottle",
	"capacity": "bomb_bag", "stones_medallions": "kokiris_emerald", "bosses": "boss", "mini_bosses": "mini_boss",
	"side_quests": "side_quest", "big_poes": "big_poe", "skulltula_rewards": "gold_skulltula",
	"child_trade": "weird_egg", "adult_trade": "pocket_egg", "dungeon_items": "dungeon_map",
	"room_keys": "small_key", "hall_of_fallen_foes": "enemy",
}

var (
	categoryAge  = map[string]string{"child_trade": "child", "adult_trade": "adult", "big_poes": "adult"}
	categoryArea = map[string]string{"skulltula_rewards": "Kakariko Village", "big_poes": "Hyrule Field"}
	childAreas   = map[string]bool{"Great Deku Tree": true, "Dodongo's Cavern": true, "Lord Jabu-Jabu's Belly": true, "Bottom of the Well": true}
	adultAreas   = map[string]bool{"Forest Temple": true, "Fire Temple": true, "Water Temple": true, "Shadow Temple": true,
		"Ice Cavern": true, "Gerudo Training Ground": true, "Ganon's Castle": true}
	wordChild = regexp.MustCompile(`(?i)\b(child|young link|as a kid)\b`)
	wordAdult = regexp.MustCompile(`(?i)\b(adult|grown-up)\b`)
)

func (c *Checklist) buildCatalog(lg *logicData) {
	important := map[string]bool{}
	for _, id := range importantCategories {
		important[id] = true
	}
	for _, cat := range c.Categories {
		if len(cat.Items) == 0 {
			continue // counters the game keeps without a list (play data)
		}
		cc := CatalogCategory{ID: cat.ID, Label: cat.Label, Kind: cat.Kind, Note: cat.Note, Icon: categoryIcons[cat.ID],
			Important: important[cat.ID], CountsToward100: cat.CountsToward100, Max: cat.Max}
		if cc.Icon == "" {
			cc.Icon = "side_quest"
		}
		for _, it := range cat.Items {
			loc := lg.Locations[fmt.Sprintf("%s#%d", cat.ID, it.Number)]
			ci := CatalogItem{ID: it.ID, Number: it.Number, Title: it.Title, Where: c.Where[it.ID], Note: loc.Note,
				Night: loc.Night, Needs: loc.Needs, Icon: it.IconID, Unsure: loc.Unsure}
			if ci.Where == "" {
				ci.Where = it.Where
			}
			if ci.Icon == "" {
				ci.Icon = cc.Icon
			}
			if e, ok := c.Entries[it.ID]; ok {
				ci.Guess = e.Confidence == "guess"
				ci.Hand = e.Detect == nil
			} else if e, ok := c.Entries[it.SameAs]; ok && it.SameAs != "" {
				ci.Guess = e.Confidence == "guess"
				ci.Hand = e.Detect == nil
			} else {
				ci.Hand = true
			}
			ci.Area = loc.Region
			if ci.Area == "" {
				ci.Area = it.Chapter
			}
			if ci.Area == "" {
				ci.Area = categoryArea[cat.ID]
			}
			if ci.Area == "" {
				if i := strings.Index(it.Name, ": "); i > 0 {
					if _, ok := lg.Regions[it.Name[:i]]; ok {
						ci.Area = it.Name[:i]
					}
				}
			}
			ci.Age = itemAge(it, cat.ID, loc, ci)
			region := ci.Area
			if r, ok := lg.RegionAliases[region]; ok {
				region = r
			}
			if _, ok := lg.Regions[region]; ok {
				start := lg.Start["child"]
				if ci.Age == "adult" {
					start = lg.Start["adult"]
				}
				ci.Route = lg.route(start, region)
				for _, w := range lg.Warps {
					if w.To == region {
						ci.Warp = w.Needs
					}
				}
			}
			cc.Items = append(cc.Items, ci)
		}
		c.Catalog = append(c.Catalog, cc)
	}
	b, err := json.Marshal(c.Catalog)
	if err == nil {
		c.CatalogJSON = b
	}
	c.LabelsJSON, _ = json.Marshal(lg.Labels)
}

func itemAge(it checklistItem, cat string, loc logicLoc, ci CatalogItem) string {
	if it.Age != "" {
		return it.Age
	}
	if loc.Age == "child" || loc.Age == "adult" {
		return loc.Age
	}
	if a := needsAge(loc.Needs); a != "" {
		return a
	}
	if a := categoryAge[cat]; a != "" {
		return a
	}
	if childAreas[ci.Area] {
		return "child"
	}
	if adultAreas[ci.Area] {
		return "adult"
	}
	ch, ad := wordChild.MatchString(ci.Where+" "+ci.Note), wordAdult.MatchString(ci.Where+" "+ci.Note)
	switch {
	case ch && !ad:
		return "child"
	case ad && !ch:
		return "adult"
	}
	return "both"
}

var ageWord = regexp.MustCompile(`\b(child|adult)\b`)

// needsAge: the age a requirement allows, "" when it doesn't say. Each
// top-level "or" branch counts: "child or Hookshot" is both ages (the
// Hookshot one is for the adult).
func needsAge(needs string) string {
	if !ageWord.MatchString(needs) {
		return ""
	}
	child, adult := false, false
	for _, branch := range splitOr(needs) {
		words := ageWord.FindAllString(branch, -1)
		if len(words) == 0 {
			return "both"
		}
		for _, w := range words {
			child = child || w == "child"
			adult = adult || w == "adult"
		}
	}
	switch {
	case child && adult:
		return "both"
	case child:
		return "child"
	}
	return "adult"
}

func splitOr(expr string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(expr); i++ {
		switch expr[i] {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth == 0 && strings.HasPrefix(expr[i:], " or ") {
			out = append(out, expr[start:i])
			start = i + 4
		}
	}
	return append(out, expr[start:])
}

// route: the shortest chain of regions from one to another on the logic's map
// (exits only, their requirements ignored: a direction, not a promise).
func (lg *logicData) route(from, to string) []string {
	if from == to {
		return []string{to}
	}
	prev := map[string]string{from: ""}
	queue := []string{from}
	for len(queue) > 0 {
		r := queue[0]
		queue = queue[1:]
		for _, next := range sortedExits(lg.Regions[r].Exits) {
			if _, seen := prev[next]; seen {
				continue
			}
			prev[next] = r
			if next == to {
				var path []string
				for at := to; at != ""; at = prev[at] {
					path = append([]string{at}, path...)
				}
				return path
			}
			queue = append(queue, next)
		}
	}
	return nil
}

func sortedExits(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out) // deterministic routes
	return out
}
