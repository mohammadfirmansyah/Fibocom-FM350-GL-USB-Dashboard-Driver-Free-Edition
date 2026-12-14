package ai

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

type sentence struct{ id, text string }

// twins returns the pairs of sentences that say nearly the same.
func twins(list []sentence, limit float64) []string {
	sets := make([]map[string]bool, len(list))
	for i, s := range list {
		sets[i] = gist(s.text)
	}
	type pair struct {
		v    float64
		text string
	}
	var found []pair
	for i := range list {
		for j := i + 1; j < len(list); j++ {
			if v := alike(sets[i], sets[j]); v >= limit {
				found = append(found, pair{v, fmt.Sprintf("%.2f %s: %q / %s: %q", v, list[i].id, list[i].text, list[j].id, list[j].text)})
			}
		}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].v > found[j].v })
	out := make([]string, len(found))
	for i, p := range found {
		out[i] = p.text
	}
	return out
}

// TestMeaningsAreDistinct: every word has an essence of its own. No two
// definitions open alike or say nearly the same, in either language; the
// lines for a page go on from the essence instead of repeating it.
func TestMeaningsAreDistinct(t *testing.T) {
	for _, lang := range []string{i18n.EN, i18n.ID} {
		var cores []sentence
		openings := map[string]string{}
		for _, g := range glossary {
			core, more := g.Core.In(lang), g.More.In(lang)
			cores = append(cores, sentence{g.ID, core})
			if n := utf8.RuneCountInString(core); n > 100 || !strings.HasSuffix(core, ".") {
				t.Errorf("[%s] %s: the essence should be one short sentence (%d characters): %q", lang, g.ID, n, core)
			}
			w := strings.Fields(strings.ToLower(core))
			first := strings.Join(w[:min(3, len(w))], " ")
			if other := openings[first]; other != "" {
				t.Errorf("[%s] %s and %s open with the same words %q", lang, other, g.ID, first)
			}
			openings[first] = g.ID
			if v := alike(gist(core), gist(more)); v >= 0.4 {
				t.Errorf("[%s] %s: \"more\" repeats the essence (%.2f): %q / %q", lang, g.ID, v, core, more)
			}
		}
		for _, s := range twins(cores, 0.45) {
			t.Errorf("[%s] two words with nearly the same essence: %s", lang, s)
		}
		for page, defs := range glossaryPages {
			var here []sentence
			for id, d := range defs {
				here = append(here, sentence{id, d.In(lang)})
				if i := glossaryIndex(id); i >= 0 {
					if v := alike(gist(d.In(lang)), gist(glossary[i].Core.In(lang))); v >= 0.4 {
						t.Errorf("[%s] %s/%s repeats the essence (%.2f): %q", lang, page, id, v, d.In(lang))
					}
				}
			}
			for _, s := range twins(here, 0.5) {
				t.Errorf("[%s] %s: two words explained nearly the same: %s", lang, page, s)
			}
		}
	}
}

// pageTexts are the texts a page can show, in English and Indonesian: its own
// script, its line of the zone header and the service texts made for it.
func pageTexts(t *testing.T) map[string][]i18n.Text {
	t.Helper()
	read := func(p string) string {
		b, err := os.ReadFile(filepath.Join("..", filepath.FromSlash(p)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	between := func(s, from, to string) string {
		i := strings.Index(s, from)
		if i < 0 {
			t.Fatalf("%q not found", from)
		}
		j := strings.Index(s[i:], to)
		if j < 0 {
			t.Fatalf("%q without its end %q", from, to)
		}
		return s[i : i+j]
	}
	str := `(?:'((?:[^'\\\n]|\\.)*)'|"((?:[^"\\\n]|\\.)*)"|` + "`([^`]*)`" + `)`
	both := regexp.MustCompile(`\bL\(\s*` + str + `\s*,\s*` + str) // L('English', 'Indonesia')
	label := regexp.MustCompile(`'([A-Z][A-Za-z0-9 /+–-]*)'`)      // 'RSRP', the same in both languages
	service := regexp.MustCompile(`(?:\bS|\bF|\bT|i18n\.[A-Za-z]+)\(\s*"((?:[^"\\]|\\.)*)",\s*"((?:[^"\\]|\\.)*)"`)
	out := map[string][]i18n.Text{}
	js := func(page, src string) {
		for _, m := range both.FindAllStringSubmatch(src, -1) {
			out[page] = append(out[page], i18n.T(m[1]+m[2]+m[3], m[4]+m[5]+m[6]))
		}
		for _, m := range label.FindAllStringSubmatch(src, -1) {
			out[page] = append(out[page], i18n.T(m[1], m[1]))
		}
	}
	goText := func(page, src string) {
		for _, m := range service.FindAllStringSubmatch(src, -1) {
			out[page] = append(out[page], i18n.T(m[1], m[2]))
		}
	}
	for _, p := range []string{"home", "ai", "signal", "usage", "sms", "sim", "stats", "achievements", "diagnostics"} {
		js(p, read("web/static/pages/"+p+".js"))
	}
	// what the service says on a page: states, reasons and advice
	for page, files := range map[string][]string{
		"home":  {"ai/insights.go", "engine/connect.go", "engine/lifecycle.go", "engine/engine.go", "engine/monitor.go", "modem/errors.go", "device/device.go"},
		"sim":   {"engine/slots.go", "modem/sim.go", "engine/numbers.go", "esim/esim.go"},
		"sms":   {"engine/sms.go", "modem/ussd.go", "modem/sms.go", "modem/apn.go"},
		"stats": {"engine/speedtest.go", "engine/stats.go"},
		"usage": {"usage/usage.go"},
	} {
		for _, f := range files {
			goText(page, read(f))
		}
	}
	goText("ai", read("ai/insights.go"))
	goText("ai", between(read("ai/nodes_a.go"), "func ansRoot(", "\n}")) // the greeting
	goText("achievements", between(read("engine/achievements.go"), "var achCatalog", "\n}"))
	goText("diagnostics", read("engine/diag.go")+read("engine/inventory.go")+read("modem/inventory.go")+read("modem/more.go"))
	js("setup", read("web/static/setup.js"))
	goText("setup", read("setup/assistant.go")+read("setup/state.go"))

	set := read("web/static/pages/settings.js")
	section := regexp.MustCompile(`\n    ([a-z]+)(?:: \{|\([a-zA-Z, ]*\) \{)\n`)
	for _, block := range []string{between(set, "const NOTES = () => ({", "\n  });"), between(set, "const RENDER = {", "\n  };")} {
		at := section.FindAllStringSubmatchIndex(block, -1)
		for i, m := range at {
			end := len(block)
			if i+1 < len(at) {
				end = at[i+1][0]
			}
			js("settings."+block[m[2]:m[3]], block[m[0]:end])
		}
	}
	js("settings.appearance", between(set, "function graphicsCard() {", "\n  }\n"))

	nav := between(read("web/static/app.js"), "function navItems() {", "\n  }\n") // the zone header
	item := regexp.MustCompile(`\{ id: '([a-z]+)'`)
	at := item.FindAllStringSubmatchIndex(nav, -1)
	for i, m := range at {
		end := len(nav)
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		js(nav[m[2]:m[3]], nav[m[0]:end])
	}
	return out
}

// TestPageMeanings: every word in the texts of a page is explained for that
// very page, in both languages.
func TestPageMeanings(t *testing.T) {
	for page, defs := range glossaryPages {
		if glossPageNames[page].EN == "" || glossPageNames[page].ID == "" {
			t.Errorf("page %q has no name", page)
		}
		for id, d := range defs {
			if glossaryIndex(id) < 0 {
				t.Errorf("%s: unknown word %q", page, id)
			}
			for _, lang := range []string{i18n.EN, i18n.ID} {
				if s := d.In(lang); strings.TrimSpace(s) == "" || !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, "?") || utf8.RuneCountInString(s) > 190 {
					t.Errorf("%s/%s [%s]: one or two clear sentences, please: %q", page, id, lang, s)
				}
			}
		}
	}
	texts := pageTexts(t)
	if len(texts) < 20 {
		t.Fatalf("texts of only %d pages found", len(texts))
	}
	for page, list := range texts {
		if glossaryPages[page] == nil {
			t.Errorf("page %q has no meanings", page)
			continue
		}
		en, id := wordsOn(t, page, list)
		for _, words := range []map[string]string{en, id} {
			for w, s := range words {
				if _, ok := pageDef(page, w); !ok {
					t.Errorf("%s: %q is on the page (%.90q) but has no meaning there", page, w, s)
				}
			}
		}
	}
}

var pageCode = regexp.MustCompile("\\$\\{(?:[^{}`]|\\{[^{}]*\\})*\\}|\\\\[nrt]|%[-+0-9.*]*[a-zA-Z]|https?://\\S+|`[^`]*`")

// wordsOn returns the terms in the texts of a page, each with a text it
// stands in, for English and for Indonesian.
func wordsOn(t *testing.T, page string, list []i18n.Text) (en, id map[string]string) {
	t.Helper()
	f := newGlossFinder(t, page)
	en, id = map[string]string{}, map[string]string{}
	look := func(words map[string]string, s string) {
		s = pageCode.ReplaceAllString(strings.ReplaceAll(s, "\\'", "'"), "…")
		for _, h := range f.find(s) {
			if words[h.id] == "" {
				words[h.id] = s
			}
		}
	}
	for _, s := range list {
		look(en, s.EN)
		look(id, s.ID)
	}
	return en, id
}

// TestBothLanguagesExplainTheSame: a word that a page explains in English is
// also explained there in Indonesian, and the other way round; otherwise one
// of the two texts uses a name the glossary does not know.
func TestBothLanguagesExplainTheSame(t *testing.T) {
	for page, list := range pageTexts(t) {
		en, id := wordsOn(t, page, list)
		for w, s := range en {
			if id[w] == "" {
				t.Errorf("%s: %q is explained in English only (%.110q)", page, w, s)
			}
		}
		for w, s := range id {
			if en[w] == "" {
				t.Errorf("%s: %q is explained in Indonesian only (%.110q)", page, w, s)
			}
		}
	}
}

// TestLessonFromAPage: a lesson opened from a page goes from the essence to
// what the word is on that page; an unknown page is ignored.
func TestLessonFromAPage(t *testing.T) {
	dir := testDataDir(t)
	store, err := config.Open(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := New(engine.New(store, engine.Options{NoModem: true}))
	ask := func(node string) string {
		var b strings.Builder
		if _, err := a.Ask(context.Background(), "", node, "local", func(ev ChatEvent) {
			if ev.Type == "delta" {
				b.WriteString(ev.Text)
			}
		}); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	dns := &glossary[glossaryIndex("dns")]
	here := defsSetNetwork["dns"].In(i18n.Lang())
	got := ask("gloss.net.dns@settings.network")
	if i, j := strings.Index(got, dns.Core.String()), strings.Index(got, here); i < 0 || j < i || !strings.Contains(got, "Windows network") {
		t.Errorf("lesson from a page: %q", got)
	}
	for _, node := range []string{"gloss.net.dns", "gloss.net.dns@nowhere"} {
		if got := ask(node); strings.Contains(got, here) || !strings.Contains(got, dns.Core.String()) {
			t.Errorf("%s: %q", node, got)
		}
	}
}

// TestLessonsSayThingsOnce: no sentence of a lesson repeats another one,
// also not when the lesson is opened from a page.
func TestLessonsSayThingsOnce(t *testing.T) {
	if got := sentences("It is 1.024 GB, e.g. 50 GB. Ask smdp.operator.com! Really?"); len(got) != 3 {
		t.Fatalf("sentences = %q", got)
	}
	if got := unsaid("Sinyal kuat itu baik. Di 3G namanya RSCP.", "Sinyal yang kuat selalu baik."); got != "Di 3G namanya RSCP." {
		t.Fatalf("unsaid = %q", got)
	}
	defer i18n.Set(i18n.EN)
	for _, lang := range []string{i18n.EN, i18n.ID} {
		i18n.Set(lang)
		for i := range glossary {
			g := &glossary[i]
			pages := []string{""}
			for page := range glossaryPages {
				if _, ok := pageDef(page, g.ID); ok {
					pages = append(pages, page)
				}
			}
			for _, page := range pages {
				_, body, _ := strings.Cut(g.answer(&turn{page: page}), "\n\n")
				list := sentences(strings.ReplaceAll(body, "\n\n", " "))
				for a := range list {
					for b := a + 1; b < len(list); b++ {
						if v := alike(gist(list[a]), gist(list[b])); v >= 0.5 {
							t.Errorf("[%s] %s from %q says it twice (%.2f): %q / %q", lang, g.ID, page, v, list[a], list[b])
						}
					}
				}
			}
		}
	}
}
