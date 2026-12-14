package ai

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/config"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/engine"
	"github.com/mohammadfirmansyah/Fibocom-FM350-GL-USB-Dashboard-Driver-Free-Edition/internal/i18n"
)

func TestGlossaryIntegrity(t *testing.T) {
	// the interface lists the words by the same chapters
	js, err := os.ReadFile(filepath.Join("..", "web", "static", "terms.js"))
	if err != nil {
		t.Fatal(err)
	}
	cats := map[string]bool{}
	for _, c := range glossCats {
		cats[c.ID] = true
		if !strings.Contains(string(js), "\n    ['"+c.ID+"', '") {
			t.Errorf("chapter %q is missing in CHAPTERS (terms.js)", c.ID)
		}
		if c.Label.EN == "" || c.Label.ID == "" || c.Intro.EN == "" || c.Intro.ID == "" {
			t.Errorf("category %s: missing text", c.ID)
		}
	}
	ids := map[string]bool{}
	words := map[string]string{}
	for _, g := range glossary {
		if ids[g.ID] {
			t.Errorf("duplicate term %s", g.ID)
		}
		ids[g.ID] = true
		if !cats[g.Cat] {
			t.Errorf("%s: unknown category %q", g.ID, g.Cat)
		}
		for name, txt := range map[string]i18n.Text{"full": g.Full, "core": g.Core, "more": g.More, "long": g.Long} {
			if strings.TrimSpace(txt.EN) == "" || strings.TrimSpace(txt.ID) == "" {
				t.Errorf("%s: %s text missing in a language", g.ID, name)
			}
		}
		if g.Name == "" || len(g.Match) == 0 {
			t.Errorf("%s: no name or no interface words", g.ID)
		}
		for _, w := range g.Match {
			k := strings.ToLower(strings.TrimPrefix(w, "~"))
			if other, dup := words[k]; dup && other != g.ID {
				t.Errorf("%q links to both %s and %s", w, other, g.ID)
			}
			words[k] = g.ID
		}
		node := catalog["gloss."+g.Cat+"."+g.ID]
		if node == nil || node.parent != "gloss."+g.Cat {
			t.Errorf("%s: not in the Smart AI tree", g.ID)
		}
		if g.Lesson != "" && catalog[g.Lesson] == nil {
			t.Errorf("%s: lesson %s does not exist", g.ID, g.Lesson)
		}
	}
	// every answer runs, also without live data, in both languages
	defer i18n.Set(i18n.EN)
	for _, lang := range []string{i18n.EN, i18n.ID} {
		i18n.Set(lang)
		for i := range glossary {
			g := &glossary[i]
			out := g.answer(&turn{s: engine.Snapshot{}})
			if !strings.Contains(out, g.Core.In(lang)) || !strings.Contains(out, g.Long.In(lang)) {
				t.Errorf("%s (%s): answer without its definition", g.ID, lang)
			}
		}
		if n := len(Glossary()); n != len(glossary) {
			t.Errorf("Glossary() returned %d of %d terms", n, len(glossary))
		}
	}
}

// TestGlossaryLearning: an opened term counts as learned, and ten of them
// earn the first glossary medal.
func TestGlossaryLearning(t *testing.T) {
	dir := testDataDir(t)
	store, err := config.Open(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New(store, engine.Options{NoModem: true})
	a := New(e)
	if n, total := a.glossaryLearned(""); n != 0 || total != len(glossary) || total < 100 {
		t.Fatalf("start: learned %d of %d", n, total)
	}
	for i := 0; i < 10; i++ {
		if _, err := a.Ask(context.Background(), "", glossaryNode(&glossary[i]), "local", func(ChatEvent) {}); err != nil {
			t.Fatal(err)
		}
	}
	learned := 0
	for _, g := range a.Glossary("id") {
		if g.Learned {
			learned++
		}
	}
	if learned != 10 {
		t.Fatalf("%d terms marked learned, want 10", learned)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		for _, m := range e.Achievements().Achievements {
			if m.ID == "gloss_10" && m.Unlocked {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("the Word Collector medal was not awarded after 10 terms")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// glossFinder finds terms the way the interface does (web/static/terms.js):
// whole words, "SIM" exact, "~band" in any letter case, both also in the
// plural or with the Indonesian "-nya"; "/pattern" for families of names.
type glossFinder struct{ words []glossWord }

type glossWord struct {
	id    string
	re    *regexp.Regexp
	plain string // in lower case, for a quick look first ("" for a pattern)
	local bool   // means this on the page in question only
}

type glossHit struct {
	start, end int
	id         string
	local      bool
}

// newGlossFinder finds the terms as they are meant on a page ("" = anywhere).
func newGlossFinder(t *testing.T, page string) *glossFinder {
	t.Helper()
	f := &glossFinder{}
	add := func(id, w string, local bool) {
		gw := glossWord{id: id, plain: strings.ToLower(strings.TrimPrefix(w, "~")), local: local}
		src := "(?:" + regexp.QuoteMeta(w) + ")(?:s|-?nya)?"
		switch w[0] {
		case '~':
			src = "(?i:" + regexp.QuoteMeta(w[1:]) + "(?:s|-?nya)?)"
		case '/':
			src, gw.plain = w[1:], ""
		}
		re, err := regexp.Compile(src)
		if err != nil {
			t.Fatalf("%s: %q: %v", id, w, err)
		}
		gw.re = re
		f.words = append(f.words, gw)
	}
	zone, _, _ := strings.Cut(page, ".")
	for _, g := range glossary {
		for _, w := range g.Match {
			add(g.ID, w, false)
		}
		local := g.MatchOn[page]
		if local == nil {
			local = g.MatchOn[zone]
		}
		for _, w := range local {
			add(g.ID, w, true)
		}
	}
	return f
}

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }

// find returns the terms in s: whole words, the longest at each place.
func (f *glossFinder) find(s string) []glossHit {
	lower := strings.ToLower(s)
	var all []glossHit
	for _, w := range f.words {
		if w.plain != "" && !strings.Contains(lower, w.plain) {
			continue
		}
		for _, m := range w.re.FindAllStringIndex(s, -1) {
			before, _ := utf8.DecodeLastRuneInString(s[:m[0]])
			after, _ := utf8.DecodeRuneInString(s[m[1]:])
			if (m[0] > 0 && wordRune(before)) || (m[1] < len(s) && wordRune(after)) {
				continue
			}
			all = append(all, glossHit{m[0], m[1], w.id, w.local})
		}
	}
	slices.SortStableFunc(all, func(a, b glossHit) int {
		switch {
		case a.start != b.start:
			return a.start - b.start
		case a.end != b.end:
			return b.end - a.end
		case a.local && !b.local:
			return -1
		case b.local && !a.local:
			return 1
		}
		return 0
	})
	var keep []glossHit
	pos := 0
	for _, h := range all {
		if h.start >= pos {
			keep = append(keep, h)
			pos = h.end
		}
	}
	return keep
}

// cover marks the bytes of s that belong to a term.
func (f *glossFinder) cover(s string) []bool {
	mark := make([]bool, len(s))
	for _, h := range f.find(s) {
		for i := h.start; i < h.end; i++ {
			mark[i] = true
		}
	}
	return mark
}

// plainCapitals are words in capitals or with digits that need no lesson:
// emphasis, button names, clock and language codes, names of products.
var plainCapitals = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`
		PC HP UI OK ID IDs EN HH JJ MM ON OFF MATI NO NEW BARU AUTO MANUAL DELETE HAPUS CEK ERROR
		MODEM SIGNAL SINYAL INTERNET TANPA AKTIF AKTIFKAN ACTIVATE
		ACTIVATION CODE KODE AKTIVASI WEBVIEW2 ADDITIONAL BROWSER ARGUMENTS MD LPT db8
		XL XLSMART AXIS IM3 smartfren4g HyperText JavaScript ISDN`) {
		m[w] = true
	}
	return m
}()

// TestGlossaryCoversInterface: every abbreviation and product-like name in
// the interface texts (English and Indonesian) has a glossary entry, so no
// page shows a technical word without an explanation.
func TestGlossaryCoversInterface(t *testing.T) {
	f := newGlossFinder(t, "")
	pairs := []*regexp.Regexp{
		regexp.MustCompile(`\bL\(\s*'((?:[^'\\]|\\.)*)',\s*'((?:[^'\\]|\\.)*)'`),
		regexp.MustCompile(`\bL\(\s*"((?:[^"\\]|\\.)*)",\s*['"]((?:[^'"\\]|\\.)*)['"]`),
		regexp.MustCompile(`label: '([A-Z][^']*)()'`), // table heads, the same in both languages
		regexp.MustCompile("L\\(\\s*`([^`]*)`,\\s*`([^`]*)`"),
		regexp.MustCompile(`(?:\bS|\bF|\bT|i18n\.[A-Za-z]+)\(\s*"((?:[^"\\]|\\.)*)",\s*"((?:[^"\\]|\\.)*)"`),
	}
	code := regexp.MustCompile("\\$\\{(?:[^{}`]|\\{[^{}]*\\})*\\}|\\\\[nrt]|%[-+0-9.*]*[a-zA-Z]|https?://\\S+|`[^`]*`")
	word := regexp.MustCompile(`[\p{L}\p{N}]+`)
	technical := regexp.MustCompile(`^(?:\p{Lu}{2,}\p{N}*s?|\p{Lu}*\p{Ll}*\p{Ll}\p{Lu}[\p{L}\p{N}]*|\p{Lu}{2,}\p{Ll}+|\p{L}+\p{N}[\p{L}\p{N}]*)$`)
	texts, missing := 0, map[string]string{}
	err := filepath.WalkDir("..", func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, "_test.go") {
			return err
		}
		if e := filepath.Ext(p); e != ".js" && e != ".go" {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, re := range pairs {
			for _, m := range re.FindAllStringSubmatch(string(b), -1) {
				for _, s := range m[1:] {
					texts++
					s = code.ReplaceAllString(s, " ")
					mark := f.cover(s)
					for _, w := range word.FindAllStringIndex(s, -1) {
						if v := s[w[0]:w[1]]; !mark[w[0]] && technical.MatchString(v) && !plainCapitals[v] && missing[v] == "" {
							missing[v] = filepath.Base(p) + ": " + s
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if texts < 5000 {
		t.Fatalf("only %d texts read: the patterns no longer match the sources", texts)
	}
	for w, where := range missing {
		t.Errorf("%q is not explained in the glossary (%.110s)", w, where)
	}
}

// TestWordQuiz: words answered right are learned, a whole quiz earns its
// medals, and results that cannot be real are refused.
func TestWordQuiz(t *testing.T) {
	dir := testDataDir(t)
	store, err := config.Open(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New(store, engine.Options{NoModem: true})
	a := New(e)
	medal := func(id string) bool {
		for _, m := range e.Achievements().Achievements {
			if m.ID == id {
				return m.Unlocked
			}
		}
		t.Fatalf("no medal %s", id)
		return false
	}
	// left after three questions: the words count, the quiz medals wait
	r, err := a.FinishQuiz([]string{"rsrp", "pdp"}, 3)
	if err != nil || r.Right != 2 || r.New != 2 || r.Learned != 2 || r.Terms != len(glossary) {
		t.Fatalf("partial quiz: %+v, %v", r, err)
	}
	if !a.prog.seen("gloss.net.pdp") || a.prog.seen("gloss.sig.sinr") {
		t.Error("the right words must be learned, and only those")
	}
	if a.progressView().Asked != 0 {
		t.Error("a quiz is not a question to Smart AI")
	}
	time.Sleep(200 * time.Millisecond)
	if medal("quiz_first") {
		t.Error("a quiz left early earned the medal")
	}
	// a perfect quiz with one known word
	r, err = a.FinishQuiz([]string{"rsrp", "sinr", "apn", "dns", "sim"}, 5)
	if err != nil || r.Right != 5 || r.New != 4 || r.Learned != 6 {
		t.Fatalf("perfect quiz: %+v, %v", r, err)
	}
	for end := time.Now().Add(5 * time.Second); !medal("quiz_first") || !medal("quiz_perfect"); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the quiz medals were not awarded")
		}
	}
	if medal("quiz_10") {
		t.Error("Quiz Champion needs ten perfect quizzes")
	}
	for name, bad := range map[string]struct {
		right []string
		total int
	}{
		"unknown word":       {[]string{"nope"}, 5},
		"same word twice":    {[]string{"rsrp", "rsrp"}, 5},
		"no questions":       {nil, 0},
		"more right than 5":  {[]string{"rsrp", "sinr", "apn"}, 2},
		"too many questions": {nil, 50},
	} {
		if _, err := a.FinishQuiz(bad.right, bad.total); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// the glossary menus and terms offer the quiz of their chapter
	for node, want := range map[string]string{"gloss": "quiz:", "gloss.sig": "quiz:sig", "gloss.net.pdp": "quiz:net"} {
		o, ok := quizOption(node)
		if !ok || o.ID != want || o.Kind != "quiz" {
			t.Errorf("%s: quiz option %+v", node, o)
		}
	}
	if _, ok := quizOption("sig.now"); ok {
		t.Error("quiz offered outside the glossary")
	}
}
