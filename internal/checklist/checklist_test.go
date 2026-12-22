package checklist

import (
	"encoding/json"
	"strings"
	"testing"

	"shiva.ddns.net/aerona-bot/oot-companion/internal/gamedata"
	"shiva.ddns.net/aerona-bot/oot-companion/internal/testutil"
	"shiva.ddns.net/aerona-bot/oot-companion/web"
)

func find(t *testing.T, cats []CategoryView, id string) (CategoryView, ItemView) {
	t.Helper()
	for _, c := range cats {
		for _, it := range c.Items {
			if it.ID == id {
				return c, it
			}
		}
	}
	t.Fatalf("no row %s", id)
	return CategoryView{}, ItemView{}
}

func TestChecklist(t *testing.T) {
	cl, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	g, _ := gamedata.ParseGameData(testutil.CheckedSave().Encode())
	cats, sum := cl.Evaluate(g, map[string]bool{"grottos.kf_storms": true})
	if sum.Hearts != 7 {
		t.Errorf("hearts = %v", sum.Hearts)
	}
	if _, it := find(t, cats, "heart_pieces.001"); it.State != "no" || it.Done || it.Where == "" {
		t.Errorf("heart piece: %+v", it)
	}
	if c, it := find(t, cats, "gold_skulltulas.001"); !it.Done || c.Done != 1 || c.Total != 100 {
		t.Errorf("skulltula: %+v (%d/%d)", it, c.Done, c.Total)
	}
	if _, it := find(t, cats, "great_fairies.zoras_fountain_farores_wind"); !it.Done {
		t.Errorf("great fairy: %+v", it)
	}
	if c, it := find(t, cats, "magic_beans_planted.001"); !it.Done || c.Kind != "counter" {
		t.Errorf("bean spot: %+v", it)
	}
	if c, it := find(t, cats, "grottos.kf_storms"); it.State != "unmapped" || !it.Manual || !it.Done || c.Done != 1 {
		t.Errorf("grotto by hand: %+v", it)
	}
	if _, it := find(t, cats, "fairy_fountains.sfm"); it.Done {
		t.Errorf("fairy fountain: %+v", it)
	}
	// Without a save: nothing done, nothing claimed
	cats, _ = cl.Evaluate(nil, nil)
	if _, it := find(t, cats, "gold_skulltulas.001"); it.Done || it.State != "unknown" {
		t.Errorf("no save: %+v", it)
	}
}

func TestCatalog(t *testing.T) {
	cl, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	items := map[string]CatalogItem{}
	cats := map[string]CatalogCategory{}
	for _, c := range cl.Catalog {
		cats[c.ID] = c
		for _, it := range c.Items {
			if it.Title == "" || it.Icon == "" || (it.Age != "child" && it.Age != "adult" && it.Age != "both") {
				t.Errorf("%s: %+v", it.ID, it)
			}
			items[it.ID] = it
		}
	}
	if _, ok := cats["my_play_data_angler"]; ok {
		t.Error("an empty play-data counter got a card")
	}
	if !cats["grottos"].Important || cats["grottos"].Icon != "grotto" || cats["songs"].Important {
		t.Error("important cards wrong")
	}
	hp := items["heart_pieces.001"]
	if hp.Age != "both" || hp.Area == "" || hp.Where == "" || strings.Contains(hp.Title, ": ") {
		t.Errorf("heart piece 1: %+v", hp)
	}
	bean := items["magic_beans_planted.001"]
	if bean.Age != "child" || bean.Area != "Zora's River" || len(bean.Route) < 2 || bean.Route[0] != "Kokiri Forest" || bean.Route[len(bean.Route)-1] != "Zora's River" {
		t.Errorf("bean 1: %+v", bean)
	}
	if it := items["grottos.colossus_scrubs"]; it.Age != "adult" || it.Where == "" || !it.Hand || it.Warp != "Requiem" {
		t.Errorf("colossus grotto: %+v", it)
	}
	if it := items["adult_trade.001"]; it.ID != "" && it.Age != "adult" {
		t.Errorf("adult trade: %+v", it)
	}
	ages := map[string]int{}
	for _, it := range items {
		ages[it.Age]++
	}
	if ages["child"] < 50 || ages["adult"] < 50 {
		t.Errorf("ages: %v", ages)
	}
	// The Portuguese texts cover every card and row name
	b, err := web.FS.ReadFile("i18n/pt-BR.json")
	if err != nil {
		t.Fatal(err)
	}
	var pt struct {
		Categories map[string]map[string]string `json:"categories"`
		Items      map[string]map[string]string `json:"items"`
		Areas      map[string]string            `json:"areas"`
		Labels     map[string]string            `json:"labels"`
	}
	if err := json.Unmarshal(b, &pt); err != nil {
		t.Fatal(err)
	}
	for _, c := range cl.Catalog {
		if pt.Categories[c.ID]["label"] == "" {
			t.Errorf("pt-BR: no label for card %s", c.ID)
		}
		for _, it := range c.Items {
			if pt.Items[it.ID]["title"] == "" {
				t.Errorf("pt-BR: no title for %s", it.ID)
			}
			if it.Where != "" && pt.Items[it.ID]["where"] == "" {
				t.Errorf("pt-BR: no where for %s", it.ID)
			}
			if it.Note != "" && pt.Items[it.ID]["note"] == "" {
				t.Errorf("pt-BR: no note for %s", it.ID)
			}
			if it.Area != "" && pt.Areas[it.Area] == "" {
				t.Errorf("pt-BR: no area %q", it.Area)
			}
			for _, r := range it.Route {
				if pt.Areas[r] == "" {
					t.Errorf("pt-BR: no area %q", r)
				}
			}
		}
	}
}

// The remake has no map or compass in Ganon's Castle, the Gerudo Training
// Ground or the final battle (confirmed in game): no such rows may appear.
func TestNoMapCompassWhereTheGameHasNone(t *testing.T) {
	cl, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cl.Catalog {
		for _, it := range c.Items {
			id := strings.ToLower(it.ID + " " + it.Title)
			for _, place := range []string{"ganon", "gerudo", "final"} {
				if strings.Contains(id, place) && (strings.Contains(id, "map") || strings.Contains(id, "compass")) {
					t.Errorf("%s: %s has no map or compass", it.ID, place)
				}
			}
		}
	}
}
