package main

// Turns a save (or the live tables) into the checklist the page shows.
// The checklist, the save mapping and the "where" texts come from Boomerang
// Tracker (MIT, data/BOOMERANG-LICENSE); data/extra.json adds lists the game
// can't be read for yet (grottos, fairy fountains), ticked by hand.

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

//go:embed data/checklist.json data/save-mapping.json data/descriptions.json data/extra.json data/logic.json data/area-colors.json
var dataFS embed.FS

type checklistItem struct {
	ID              string `json:"id"`
	Number          int    `json:"number"`
	Name            string `json:"name"`
	Chapter         string `json:"chapter"`
	SameAs          string `json:"sameAs"`
	CountsToward100 *bool  `json:"countsToward100"`
	IconID          string `json:"iconId"`
	Age             string `json:"age"`   // extra.json: child, adult, both
	Where           string `json:"where"` // extra.json: how to find it
	Title           string `json:"-"`     // the name without the area
}

type checklistCategory struct {
	ID              string          `json:"id"`
	Label           string          `json:"label"`
	Kind            string          `json:"kind"`
	Max             int             `json:"max"`
	CountsToward100 bool            `json:"countsToward100"`
	Note            string          `json:"note"`
	Items           []checklistItem `json:"items"`
}

type mappingEntry struct {
	Detect     *Rule  `json:"detect"`
	Confidence string `json:"confidence"`
}

type Checklist struct {
	Categories []checklistCategory
	Entries    map[string]mappingEntry
	Counters   map[string]CounterRule
	Where      map[string]string
	MaxHearts  Rule
	HeartsHeld Rule
	Tokens     Rule
	// static, for the page
	Catalog     []CatalogCategory
	CatalogJSON []byte
	LabelsJSON  []byte // requirement ids -> English names
}

func LoadChecklist() (*Checklist, error) {
	var cl struct {
		Categories []checklistCategory `json:"categories"`
	}
	var extra struct {
		Categories []checklistCategory `json:"categories"`
	}
	var mapping struct {
		Entries  map[string]mappingEntry `json:"entries"`
		Counters map[string]CounterRule  `json:"counters"`
		Derived  struct {
			MaxHearts       Rule `json:"maxHearts"`
			HeartPiecesHeld Rule `json:"heartPiecesHeld"`
			Tokens          Rule `json:"goldSkulltulaTokens"`
		} `json:"derived"`
	}
	var desc struct {
		Rows map[string]struct {
			Title string `json:"title"`
			Where string `json:"where"`
		} `json:"rows"`
	}
	var lg logicData
	for name, target := range map[string]any{
		"data/checklist.json": &cl, "data/extra.json": &extra,
		"data/save-mapping.json": &mapping, "data/descriptions.json": &desc, "data/logic.json": &lg,
	} {
		b, err := dataFS.ReadFile(name)
		if err == nil {
			err = json.Unmarshal(b, target)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	c := &Checklist{Entries: mapping.Entries, Counters: mapping.Counters, Where: map[string]string{},
		MaxHearts: mapping.Derived.MaxHearts, HeartsHeld: mapping.Derived.HeartPiecesHeld, Tokens: mapping.Derived.Tokens}
	c.Categories = append(cl.Categories, extra.Categories...)
	for ci := range c.Categories {
		for ii, it := range c.Categories[ci].Items {
			title := it.Name
			if i := strings.Index(title, ": "); i > 0 && it.Chapter != "" && title[:i] == it.Chapter {
				title = title[i+2:]
			}
			c.Categories[ci].Items[ii].Title = title
			if d, ok := desc.Rows[it.ID]; ok {
				if d.Title != "" {
					c.Categories[ci].Items[ii].Title = d.Title
				}
				c.Where[it.ID] = d.Where
				if d.Title != "" {
					if it.Chapter != "" {
						c.Categories[ci].Items[ii].Name = it.Chapter + ": " + d.Title
					} else {
						c.Categories[ci].Items[ii].Name = d.Title
					}
				}
			}
		}
	}
	c.buildCatalog(&lg)
	return c, nil
}

// ---------- what the page gets ----------

// ItemView: a row's progress. Names, texts and the rest are in the catalog.
type ItemView struct {
	ID     string `json:"id"`
	Name   string `json:"-"`
	Where  string `json:"-"`
	State  string `json:"state"` // yes, no, unknown, unmapped (no rule: ticked by hand)
	Manual bool   `json:"manual,omitempty"`
	Done   bool   `json:"done"`
	Guess  bool   `json:"-"` // the rule is only a guess in the mapping (in the catalog)
}

type CategoryView struct {
	ID              string     `json:"id"`
	Label           string     `json:"-"`
	Kind            string     `json:"kind"`
	CountsToward100 bool       `json:"-"`
	Note            string     `json:"-"`
	Done            int        `json:"done"`
	Total           int        `json:"total"`
	Value           *int       `json:"value,omitempty"` // counters: the game's own count
	Items           []ItemView `json:"items"`
}

type Summary struct {
	Hearts     float64 `json:"hearts"`
	PiecesHeld int     `json:"piecesHeld"`
	Tokens     int     `json:"tokens"`
	Percent    float64 `json:"percent"`
}

func (c *Checklist) Evaluate(g *GameData, manual map[string]bool) ([]CategoryView, Summary) {
	var cats []CategoryView
	done100, total100 := 0, 0
	state := func(id string) (State, bool, bool) {
		e, ok := c.Entries[id]
		if !ok || e.Detect == nil {
			return "", false, false
		}
		if g == nil {
			return Unknown, true, e.Confidence == "guess"
		}
		return e.Detect.Evaluate(g), true, e.Confidence == "guess"
	}
	for _, cat := range c.Categories {
		v := CategoryView{ID: cat.ID, Label: cat.Label, Kind: cat.Kind, CountsToward100: cat.CountsToward100, Note: cat.Note, Items: []ItemView{}}
		for _, it := range cat.Items {
			iv := ItemView{ID: it.ID, Name: it.Name, Where: c.Where[it.ID], State: "unmapped"}
			s, mapped, guess := state(it.ID)
			if !mapped && it.SameAs != "" {
				s, mapped, guess = state(it.SameAs)
			}
			if mapped && g != nil {
				iv.State = string(s)
			} else if mapped {
				iv.State = string(Unknown)
			}
			iv.Guess = guess
			iv.Manual = manual[it.ID] && iv.State != string(Yes)
			iv.Done = iv.State == string(Yes) || iv.Manual
			v.Items = append(v.Items, iv)
		}
		if cat.Kind == "counter" {
			v.Total = cat.Max
			if ctr, ok := c.Counters[cat.ID]; ok && g != nil {
				if n, ok := ctr.Evaluate(g); ok {
					v.Value = &n
					v.Done = min(n, cat.Max)
				}
			}
			if cat.CountsToward100 {
				done100 += v.Done
				total100 += cat.Max
			}
		} else {
			v.Total = len(v.Items)
			for i, iv := range v.Items {
				if iv.Done {
					v.Done++
				}
				counts := cat.CountsToward100
				if p := cat.Items[i].CountsToward100; p != nil {
					counts = *p
				}
				if cat.CountsToward100 && counts {
					total100++
					if iv.Done {
						done100++
					}
				}
			}
		}
		cats = append(cats, v)
	}
	var sum Summary
	if g != nil {
		if v, ok := g.read(c.MaxHearts); ok {
			f, _ := number(v)
			sum.Hearts = f / 4
		}
		if v, ok := g.read(c.HeartsHeld); ok {
			f, _ := number(v)
			sum.PiecesHeld = int(f)
		}
		if v, ok := g.read(c.Tokens); ok {
			f, _ := number(v)
			sum.Tokens = int(f)
		}
	}
	if total100 > 0 {
		sum.Percent = float64(done100) * 100 / float64(total100)
	}
	return cats, sum
}

// ---------- hand ticks (unmapped rows), shared by every browser ----------

type ManualStore struct {
	mu   sync.Mutex
	path string
	data map[string]bool
}

func OpenManual(path string) *ManualStore {
	m := &ManualStore{path: path, data: map[string]bool{}}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &m.data)
	}
	return m
}

func (m *ManualStore) Snapshot() map[string]bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]bool, len(m.data))
	for k, v := range m.data {
		out[k] = v
	}
	return out
}

func (m *ManualStore) Set(id string, on bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if on {
		m.data[id] = true
	} else {
		delete(m.data, id)
	}
	b, _ := json.MarshalIndent(m.data, "", "  ")
	if err := os.MkdirAll(filepath.Dir(m.path), 0o755); err != nil {
		return err
	}
	tmp := m.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, m.path)
}
